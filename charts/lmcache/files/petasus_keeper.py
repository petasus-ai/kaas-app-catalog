# LMCache's coordinator, with the part that keeps the volume in order.
#
# LMCache holds the limits and the use of each salt in memory alone, and learns of files from events: after a new
# start it would neither count nor delete what is on the volume. This reads the volume when it starts and once in a
# while after that, deletes what nobody has read for long, and empties the cache of a salt when it is told to. The
# limits come from the platform, all at once, by PUT /petasus/state: nothing is deleted for a limit before the
# first one, as a limit that has not come yet would count as none.
import argparse
import asyncio
import contextlib
import os
import re
import shutil
import time
from dataclasses import asdict

import petasus_redact

if __name__ == "__main__":
    petasus_redact.install()

import httpx
from fastapi import APIRouter, HTTPException, Request
from fastapi.responses import JSONResponse

from lmcache.logging import init_logger
from lmcache.v1.distributed.api import Tier
from lmcache.v1.distributed.key_codec import decode_fs_filename, encode_fs_filename
from lmcache.v1.mp_coordinator.api import CacheEventBatch, CacheEventEntry, CacheEventType
from lmcache.v1.mp_coordinator.controllers.eviction_controller import FleetEvictionController
from lmcache.v1.mp_coordinator.utils.http import instance_url
from lmcache.v1.mp_coordinator.views.instance_registry import InstanceRegistry
from lmcache.v1.mp_coordinator.views.usage_manager import CacheUsageManager
from lmcache.v1.multiprocess.cache_control.object_service import MAX_DELETE_BATCH

logger = init_logger(__name__)

SALT = re.compile(r"[0-9a-f]{64}")
# A file that a server is writing has this ending. One this old is of a server that stopped in the middle.
TMP, TMP_AGE = ".tmp", 3600
# A file is marked as read once in this time, so that a chunk that is read all day costs one write an hour.
MARK_EVERY = 3600
GIB = 1024**3
DIRECTORY = "petasus-cache-"
# A server that writes and reads this long is no storage for a cache.
SPEED_TIMEOUT = 900


def salt_of(name):
    """The salt in a file's name, "" when it has none, or None when the file is not LMCache's."""
    stem, dot, end = name.rpartition(".")
    if dot + end not in (".data", TMP):
        return None
    parts = stem.split("@")
    if len(parts) not in (4, 5, 6):
        return None
    return parts[4] if len(parts) > 4 else ""


def scan(path):
    """What is on the volume: the files by name with their size and time, and the unfinished ones."""
    files, unfinished = {}, {}
    with os.scandir(path) as entries:
        for entry in entries:
            if salt_of(entry.name) is None:
                continue
            try:
                stat = entry.stat(follow_symlinks=False)
            except FileNotFoundError:
                continue
            (unfinished if entry.name.endswith(TMP) else files)[entry.name] = (stat.st_size, stat.st_mtime)
    return files, unfinished


def unlink(path, names):
    """Deletes files, and says which are gone. One that another deleted first is gone too."""
    gone, failed = [], 0
    for name in names:
        try:
            os.unlink(os.path.join(path, name))
        except FileNotFoundError:
            pass
        except OSError as error:
            failed += 1
            logger.warning("a file was not deleted: %s", error.strerror)
            continue
        gone.append(name)
    return gone, failed


def drop_others(path):
    """Deletes the caches of other encryption keys: each key has a directory of its own beside this one."""
    parent, own = os.path.split(os.path.realpath(path))
    if not own.startswith(DIRECTORY):
        return
    with os.scandir(parent) as entries:
        others = [e.path for e in entries if e.name.startswith(DIRECTORY) and e.name != own and e.is_dir(follow_symlinks=False)]
    for other in others:
        shutil.rmtree(other, ignore_errors=True)


def key_of(name):
    try:
        return decode_fs_filename(name)
    except ValueError:
        return None


class KeeperController(FleetEvictionController):
    """The coordinator's own deletion by limits, which goes by what is really on the volume."""

    def __init__(self, *args, path, scan_interval, **kwargs):
        super().__init__(*args, **kwargs)
        self._path = path
        self._scan_interval = scan_interval
        self._wake = asyncio.Event()
        self._scanning = asyncio.Lock()
        self._marked = {}
        self._http = None
        self.retention = 0.0
        self.pending = set()
        self.scanned_at = 0.0
        self.scan_error = ""
        self.scan_now = True
        self.speed = {}
        self.started_at = time.time()

    @classmethod
    def from_config(cls, config, views):
        return cls(
            usage_manager=views.get(CacheUsageManager),
            registry=views.get(InstanceRegistry),
            eviction_ratio=config.eviction_ratio,
            trigger_watermark=config.trigger_watermark,
            check_interval=config.eviction_check_interval,
            path=config.extra_config["path"],
            scan_interval=float(config.extra_config["scan_interval"]),
        )

    # What the servers report.

    def consume(self, batch):
        super().consume(batch)
        if batch.tier == Tier.L2 and batch.event_type == CacheEventType.ACCESS:
            now = time.time()
            keys = [entry.key.to_object_key() for entry in batch.entries]
            keys = [key for key in keys if now - self._marked.get(key, 0) > MARK_EVERY]
            if keys:
                self._marked.update(dict.fromkeys(keys, now))
                with contextlib.suppress(RuntimeError):
                    asyncio.get_running_loop().run_in_executor(None, self._mark, keys)

    def _mark(self, keys):
        # The time of a file is when it was last used, so the order outlives a restart. A volume need not keep
        # the time of a read.
        for key in keys:
            with contextlib.suppress(OSError):
                os.utime(os.path.join(self._path, encode_fs_filename(key)))

    # The volume.

    def _tell(self, event, sizes):
        """Counts keys as a server's report would: with the same backend, so that no file counts twice."""
        for start in range(0, len(sizes), 1000):
            entries = [CacheEventEntry(key=key.to_encoded_object_key(), size_bytes=size) for key, size in sizes[start : start + 1000]]
            batch = CacheEventBatch(
                instance_id="keeper", incarnation=1, seq=1, event_type=event, tier=Tier.L2, backend="fs", entries=entries, shared=True
            )
            self._usage_manager.consume(batch)
            FleetEvictionController.consume(self, batch)

    def _tracked(self, tier):
        with self._usage_manager._lock:
            return {place[1] for place in self._usage_manager._placement_sizes if place[0] == tier}

    async def scan(self):
        """Brings the count in line with the volume, and deletes what is too old and what is to be emptied."""
        async with self._scanning:
            await asyncio.to_thread(drop_others, self._path)
            files, unfinished = await asyncio.to_thread(scan, self._path)
            now = time.time()
            await asyncio.to_thread(unlink, self._path, [name for name, (_, at) in unfinished.items() if now - at > TMP_AGE])
            if self.retention:
                old = [name for name, (_, at) in files.items() if now - at > self.retention]
                await self._forget(old, files)
            on_volume = {key: name for name in files if (key := key_of(name)) is not None}
            tracked = self._tracked(Tier.L2)
            # Servers write and delete meanwhile, so what differs is looked at again.
            new = [key for key in on_volume if key not in tracked]
            new = await asyncio.to_thread(lambda: [key for key in new if os.path.exists(os.path.join(self._path, on_volume[key]))])
            # The oldest first: that is the order in which they go.
            new.sort(key=lambda key: files[on_volume[key]][1])
            self._tell(CacheEventType.STORE, [(key, files[on_volume[key]][0]) for key in new])
            lost = [key for key in tracked if key not in on_volume]
            lost = await asyncio.to_thread(lambda: [key for key in lost if not os.path.exists(os.path.join(self._path, encode_fs_filename(key)))])
            self._tell(CacheEventType.DELETE, [(key, 0) for key in lost])
            self._marked = {key: at for key, at in self._marked.items() if now - at < MARK_EVERY}
            self.scanned_at, self.scan_error = time.time(), ""

    async def _forget(self, names, files):
        gone, failed = await asyncio.to_thread(unlink, self._path, names)
        self._tell(CacheEventType.DELETE, [(key, 0) for name in gone if (key := key_of(name)) is not None])
        for name in gone:
            files.pop(name, None)
        return failed

    async def _purge(self):
        """Empties the cache of the salts in pending, on the volume and in the memory of every server."""
        async with self._scanning:
            salts = set(self.pending)
            everything = "*" in salts
            failed = 0
            keys = [key for key in self._tracked(Tier.L1) if everything or key.cache_salt in salts]
            failed += await self._delete_in_memory(keys)
            files, unfinished = await asyncio.to_thread(scan, self._path)
            names = [name for name in (*files, *unfinished) if everything or salt_of(name) in salts]
            failed += await self._forget(names, files)
            # A chunk that was on its way to the volume comes after the look at it.
            files, unfinished = await asyncio.to_thread(scan, self._path)
            left = [name for name in (*files, *unfinished) if everything or salt_of(name) in salts]
            if not failed and not left:
                self.pending -= salts

    async def _delete_in_memory(self, keys):
        failed = 0
        for server in self._registry.all_instances() if keys else []:
            for start in range(0, len(keys), MAX_DELETE_BATCH):
                body = {"tier": "l1", "keys": [asdict(key.to_encoded_object_key()) for key in keys[start : start + MAX_DELETE_BATCH]]}
                try:
                    answer = await self._http.request("DELETE", instance_url(server, "/cache/objects"), json=body)
                    answer.raise_for_status()
                    # A chunk that is being read stays, and is deleted at the next try.
                    failed += answer.json().get("skipped", 0)
                except (httpx.HTTPError, ValueError) as error:
                    failed += 1
                    logger.warning("the memory of a server was not emptied: %s", type(error).__name__)
        return failed

    async def _keep(self):
        next_scan = 0.0
        while True:
            try:
                if self.pending:
                    await self._purge()
                if self.scan_now or time.monotonic() >= next_scan:
                    await self.scan()
                    self.scan_now = False
                    next_scan = time.monotonic() + self._scan_interval
            except OSError as error:
                # Such as a volume that does not answer. The error may have a file's name, its text has not.
                self.scan_error = error.strerror or type(error).__name__
                logger.warning("the volume was not read: %s", self.scan_error)
            except Exception as error:
                self.scan_error = type(error).__name__
                logger.exception("the volume was not kept")
            self._wake.clear()
            with contextlib.suppress(asyncio.TimeoutError):
                await asyncio.wait_for(self._wake.wait(), 10 if self.pending or self.scan_error else max(1.0, next_scan - time.monotonic()))

    def compute_eviction_plan(self):
        # Before the volume is read once, the oldest files are not known.
        return super().compute_eviction_plan() if self.scanned_at else {}

    @contextlib.asynccontextmanager
    async def run(self, runtime):
        self._http = runtime.http_client
        task = asyncio.create_task(self._keep())
        try:
            async with super().run(runtime):
                yield
        finally:
            task.cancel()
            with contextlib.suppress(asyncio.CancelledError):
                await task

    # The speed of the volume.

    async def measure(self, size, threads):
        """Every server writes and then reads at once with the others. The state has the result, node by node."""
        servers = self._registry.all_instances()
        nodes = {server.instance_id: {"node": server.instance_id} for server in servers}

        async def one(server, step):
            result = nodes[server.instance_id]
            if step == "read" and result.get("error"):
                return
            try:
                answer = await self._http.post(instance_url(server, "/petasus/speed"), json={"step": step, "bytes": size, "threads": threads}, timeout=SPEED_TIMEOUT)
                answer.raise_for_status()
                answer = answer.json()
            except (httpx.HTTPError, ValueError) as error:
                answer = {"error": f"the server did not answer: {type(error).__name__}"}
            if step == "clean":
                return
            if "bytesPerSecond" in answer:
                result[step + "BytesPerSecond"] = answer["bytesPerSecond"]
            if "p99Seconds" in answer:
                result[step + "P99Seconds"] = answer["p99Seconds"]
            result.update({name: answer[name] for name in ("fileSystem", "transport", "direct", "error") if name in answer})

        try:
            for step in ("write", "read"):
                await asyncio.gather(*(one(server, step) for server in servers))
        finally:
            await asyncio.gather(*(one(server, "clean") for server in servers))
            self.speed = {**self.speed, "running": False, "finishedAt": time.time(), "nodes": sorted(nodes.values(), key=lambda n: n["node"])}

    def start_speed_test(self, size, threads):
        if self.speed.get("running"):
            raise HTTPException(status_code=409, detail="a test is running")
        servers = len(self._registry.all_instances())
        if not servers:
            raise HTTPException(status_code=409, detail="no server is registered")
        volume = os.statvfs(self._path)
        if volume.f_bavail * volume.f_frsize < size * servers * 1.1:
            raise HTTPException(status_code=507, detail="the volume has too little free space for the test")
        self.speed = {"running": True, "startedAt": time.time(), "bytes": size, "nodes": []}
        self._speed_task = asyncio.create_task(self.measure(size, threads))

    # What the platform tells and asks.

    def set_state(self, state):
        """The limits of all salts, whole: a salt that is not in it has no room, and loses what it has."""
        limits = {salt: int(size) for salt, size in state["limits"].items()}
        purge = set(state.get("purge", []))
        if any(not SALT.fullmatch(salt) for salt in limits) or any(not SALT.fullmatch(salt) for salt in purge - {"*"}):
            raise ValueError("a salt is 64 hexadecimal digits")
        if any(size < 0 for size in limits.values()):
            raise ValueError("a limit is not negative")
        retention = float(state.get("retentionSeconds", 0))
        if retention < 0:
            raise ValueError("retentionSeconds is not negative")
        for entry in self.quota.list_quotas():
            if entry.cache_salt not in limits:
                self.quota.delete_quota(entry.cache_salt)
        for salt, size in limits.items():
            self.quota.set_quota(salt, size)
        # Last: from here on, a salt without a limit is emptied.
        self.quota.set_default_limit_bytes(0)
        shorter = retention and (not self.retention or retention < self.retention)
        self.retention = retention
        self.pending |= purge
        self.scan_now = self.scan_now or bool(shorter)
        if purge or shorter:
            self._wake.set()

    def state(self):
        try:
            volume = os.statvfs(self._path)
            total, free = volume.f_blocks * volume.f_frsize, volume.f_bavail * volume.f_frsize
        except OSError:
            total = free = 0
        used = self._usage_manager.get_bytes_by_salt(Tier.L2)
        return {
            "startedAt": self.started_at,
            "scannedAt": self.scanned_at,
            "error": self.scan_error,
            "ready": self.quota.get_default_limit_bytes() is not None,
            "totalBytes": total,
            "freeBytes": free,
            "usedBytes": sum(used.values()),
            "servers": len(self._registry.all_instances()),
            "purging": sorted(self.pending),
            "speed": self.speed,
            "salts": {
                salt: {"usedBytes": used.get(salt, 0), "limitBytes": self.quota.get_limit_bytes(salt) if self.quota.has_quota(salt) else 0}
                for salt in {*used, *(entry.cache_salt for entry in self.quota.list_quotas())}
            },
        }

    def get_routers(self):
        router = APIRouter()

        @router.get("/petasus/state")
        async def get_state():
            return await asyncio.to_thread(self.state)

        @router.put("/petasus/state")
        async def put_state(request: Request):
            try:
                self.set_state(await request.json())
            except (KeyError, TypeError, AttributeError, ValueError) as error:
                raise HTTPException(status_code=400, detail=str(error)) from None
            return JSONResponse({"ok": True})

        @router.post("/petasus/speed", status_code=202)
        async def post_speed(body: dict):
            size, threads = body.get("bytes", 8 * GIB), body.get("threads", 16)
            if not isinstance(size, int) or not 0 < size <= 1024 * GIB or not isinstance(threads, int) or not 1 <= threads <= 64:
                raise HTTPException(status_code=400, detail="bytes is up to 1 TiB, and threads 1 to 64")
            self.start_speed_test(size, threads)
            return {"ok": True}

        return (router,)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--path", required=True)
    parser.add_argument("--port", type=int, default=9300)
    parser.add_argument("--key-file", required=True)
    parser.add_argument("--check-interval", type=float, default=5.0)
    parser.add_argument("--scan-interval", type=float, default=21600.0)
    parser.add_argument("--eviction-ratio", type=float, default=0.1)
    args = parser.parse_args()
    for name in ("LMCACHE_API_KEY", "LMCACHE_API_KEY_FILE"):
        os.environ.pop(name, None)
    os.umask(0o077)
    os.makedirs(args.path, exist_ok=True)

    import uvicorn

    from lmcache.v1.mp_coordinator.app import create_app
    from lmcache.v1.mp_coordinator.config import MPCoordinatorConfig
    from lmcache.v1.mp_coordinator.http_auth import CoordinatorAuthenticationConfig
    from lmcache.v1.mp_coordinator.observability import init_coordinator_metrics

    config = MPCoordinatorConfig(
        host="0.0.0.0",
        port=args.port,
        eviction_check_interval=args.check_interval,
        eviction_ratio=args.eviction_ratio,
        extra_config={
            "controller_packages": ["petasus_keeper"],
            "disabled_controllers": ["FleetEvictionController"],
            "path": args.path,
            "scan_interval": args.scan_interval,
        },
    )
    init_coordinator_metrics(config)
    app = create_app(config, http_authentication=CoordinatorAuthenticationConfig.from_sources([args.key_file]))
    # No log of requests: LMCache's own paths have the salt in them.
    uvicorn.run(app, host=config.host, port=config.port, log_level="warning", access_log=False, timeout_keep_alive=config.timeout_keep_alive)


if __name__ == "__main__":
    main()
