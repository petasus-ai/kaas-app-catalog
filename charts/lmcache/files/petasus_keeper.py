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
# The end of the salt of a call of a service that has a part of its own (charts/litellm/files/petasus_hooks.py). What
# is before it is the workspace's, so that no workspace finds what another stored.
TAG = re.compile(r"[0-9a-f]{16}")
# What this keeper does besides the limits of whole workspaces, for the platform to know before it asks for it.
SUPPORTS = ["services", "whenFull", "mounts"]
# What is done when a part is full: the oldest goes, or nothing more is stored.
EVICT, STOP = "evict", "stop"
# As good as no limit, for LMCache's own plan.
NO_LIMIT = 2**62
# A model that shares less than its workspace, or keeps it for a shorter time, has that behind the salt that the gateway
# gave, of a workspace or of a service (charts/vllm/files/petasus_lmcache.py): who shares it, and the days.
SCOPED = re.compile(r"([0-9a-f]{64})-[0-9a-f]{16}-([0-9]{1,4})")
DAY = 86400
# A file that a server is writing has this ending. One this old is of a server that stopped in the middle.
TMP, TMP_AGE = ".tmp", 3600
# A file is marked as read once in this time, so that a chunk that is read all day costs one write an hour. It is more
# often where a part is kept for hours alone, as the mark is what its age is counted from.
MARK_EVERY = 3600
# The volume is read no more often than this, however short a part is kept.
SCAN_LEAST = 900
# A server that started again is told after this long of what it is to store.
TELL_EVERY = 60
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


def workspace_of(salt):
    """The salt as the gateway gave it, of a workspace or of a service with a part of its own. The limits go by it,
    whoever in the workspace shares the file."""
    scoped = SCOPED.fullmatch(salt)
    return scoped[1] if scoped else salt


def kept_for(salt, longest):
    """The seconds that a file stays unread: the model's own days, and never more than its part's. 0: without end."""
    scoped = SCOPED.fullmatch(salt)
    own = int(scoped[2]) * DAY if scoped else 0
    return min(own, longest) if own and longest else own or longest


class Together:
    """LMCache's count or limits, with all the salts that the gateway gave as one taken as one (workspace_of)."""

    def __init__(self, of):
        self._of = of

    def __getattr__(self, name):
        return getattr(self._of, name)

    def get_salt_bytes(self, tier, salt):
        workspace = workspace_of(salt)
        return sum(size for each, size in self._of.get_bytes_by_salt(tier).items() if workspace_of(each) == workspace)

    def effective_limit_bytes(self, salt):
        return self._of.effective_limit_bytes(workspace_of(salt))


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
        self._usage_manager, self._quota_manager = Together(self._usage_manager), Together(self._quota_manager)
        self._path = path
        self._scan_interval = scan_interval
        self._wake = asyncio.Event()
        self._scanning = asyncio.Lock()
        self._marked = {}
        self._http = None
        self.retention = 0.0
        # Bytes by salt, and (bytes, seconds) by tag: what the platform wants. LMCache's quotas follow from these.
        self.limits = {}
        self.services = {}
        # The beginnings of the salts of the workspaces that there are, or None for any.
        self.callers = None
        self.when_full = EVICT
        self._told = {}
        # How each node is connected to the volume, by its name.
        self.mounts = {}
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
            keys = [key for key in keys if now - self._marked.get(key, 0) > min(MARK_EVERY, (self._retention_of(key.cache_salt) or MARK_EVERY * 4) / 4)]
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
            old = [name for name, (_, at) in files.items() if (kept := self._retention_of(salt_of(name))) and now - at > kept]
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
            keys = [key for key in self._tracked(Tier.L1) if everything or workspace_of(key.cache_salt) in salts]
            failed += await self._delete_in_memory(keys)
            files, unfinished = await asyncio.to_thread(scan, self._path)
            names = [name for name in (*files, *unfinished) if everything or workspace_of(salt_of(name)) in salts]
            failed += await self._forget(names, files)
            # A chunk that was on its way to the volume comes after the look at it.
            files, unfinished = await asyncio.to_thread(scan, self._path)
            left = [name for name in (*files, *unfinished) if everything or workspace_of(salt_of(name)) in salts]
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
                    next_scan = time.monotonic() + self.scan_every()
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

    # Who has which part, and how full it is.

    def _tag_of(self, salt):
        """The service whose part a salt is of, or "" for that of a whole workspace."""
        salt = workspace_of(salt)
        known = self.callers is None or salt[:48] in self.callers
        return salt[48:] if len(salt) == 64 and salt not in self.limits and known and salt[48:] in self.services else ""

    def _retention_of(self, salt):
        """The seconds that a file of this salt stays unread: what its part has, or less where the model says so."""
        tag = self._tag_of(salt or "")
        return kept_for(salt or "", self.services[tag][1] if tag else self.retention)

    def scan_every(self):
        shortest = min((kept for _, kept in self.services.values() if kept), default=0)
        return max(SCAN_LEAST, min(self._scan_interval, shortest / 4)) if shortest else self._scan_interval

    def _used(self):
        """The bytes on the volume by the salts that the gateway gave."""
        used = {}
        for salt, size in self._usage_manager.get_bytes_by_salt(Tier.L2).items():
            used[workspace_of(salt)] = used.get(workspace_of(salt), 0) + size
        return used

    def _parts(self, used):
        """The bytes that each part holds and may hold, by its salt or its tag: what several workspaces asked of one
        service is one part."""
        parts = {**{salt: [0, size] for salt, size in self.limits.items()}, **{tag: [0, size] for tag, (size, _) in self.services.items()}}
        for salt, size in used.items():
            part = parts.get(self._tag_of(salt) or salt)
            if part:
                part[0] += size
        return parts

    def _settle(self):
        """Turns the parts into LMCache's quotas, of which each is of one salt."""
        used = self._used()
        parts = self._parts(used)
        for entry in self.quota.list_quotas():
            if (self._tag_of(entry.cache_salt) or entry.cache_salt) not in parts:
                self.quota.delete_quota(entry.cache_salt)
        for salt in {*used, *self.limits}:
            part = parts.get(self._tag_of(salt) or salt)
            if not part:
                continue
            full = part[0] >= part[1] and (self.when_full == EVICT or not part[1])
            # Of a full part, each salt is as good as over: the oldest of each goes.
            self.quota.set_quota(salt, min(part[1], used.get(salt, 0)) if full else NO_LIMIT)
        return parts

    def compute_eviction_plan(self):
        # Before the volume is read once, the oldest files are not known. Before the first limits, nothing goes.
        if not self.scanned_at or self.quota.get_default_limit_bytes() is None:
            return {}
        self._settle()
        return super().compute_eviction_plan()

    def stores(self):
        """The salts and the tags of which the servers are to store: those of a part that has room, or whose oldest
        makes room. None before the first parts are known: then it is all."""
        if self.quota.get_default_limit_bytes() is None:
            return None
        parts = self._parts(self._used())
        return sorted(name for name, (used, size) in parts.items() if size and (self.when_full == EVICT or used < size))

    async def tell_servers(self):
        """Tells each server when that has changed, and now and then, as one that started again has forgotten it. An
        older server does not know the path, and stores all."""
        stores, now = self.stores(), time.monotonic()
        if stores is None:
            return
        known = {"stores": stores, "services": sorted(self.services)}
        servers = {server.instance_id: server for server in self._registry.all_instances()}
        self._told = {name: told for name, told in self._told.items() if name in servers}
        for name, server in servers.items():
            last, at = self._told.get(name, (None, 0.0))
            if last == known and now - at < TELL_EVERY:
                continue
            try:
                answer = await self._http.post(instance_url(server, "/petasus/parts"), json=known, timeout=10)
                if answer.status_code != 404:
                    answer.raise_for_status()
                self._told[name] = (known, now)
            except httpx.HTTPError as error:
                logger.warning("a server was not told what to store: %s", type(error).__name__)

    async def _tell_servers(self):
        while True:
            try:
                await self.tell_servers()
            except Exception:
                logger.exception("the servers were not told what to store")
            await asyncio.sleep(max(self._check_interval, 1.0))

    async def look_at_mounts(self):
        """Asks each server how its node is connected, which a new mount may change. An older one does not say."""
        found = {}
        for server in self._registry.all_instances():
            try:
                answer = await self._http.get(instance_url(server, "/petasus/mount"), timeout=10)
                if answer.status_code == 200:
                    mount = answer.json()
                    found[str(mount["node"])] = {name: str(mount[name]) for name in ("fileSystem", "transport")}
            except (httpx.HTTPError, ValueError, KeyError, TypeError) as error:
                logger.warning("a server did not say how it is connected: %s", type(error).__name__)
        self.mounts = found

    async def _look_at_mounts(self):
        while True:
            try:
                await self.look_at_mounts()
            except Exception:
                logger.exception("the servers were not asked how they are connected")
            # Sooner again while none has come yet, as after a start.
            await asyncio.sleep(TELL_EVERY if self.mounts else 10)

    @contextlib.asynccontextmanager
    async def run(self, runtime):
        self._http = runtime.http_client
        tasks = [asyncio.create_task(self._keep()), asyncio.create_task(self._tell_servers()), asyncio.create_task(self._look_at_mounts())]
        try:
            async with super().run(runtime):
                yield
        finally:
            for task in tasks:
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
        """All parts, whole: limits by the salt of a workspace, and services by the tag of a service, each with its
        bytes and its own retentionSeconds. A salt that is of none of them has no room, and loses what it has, and so
        does one of a service that is of none of the callers: its workspace is gone."""
        limits = {salt: int(size) for salt, size in state["limits"].items()}
        purge = set(state.get("purge", []))
        if any(not SALT.fullmatch(salt) for salt in limits) or any(not SALT.fullmatch(salt) for salt in purge - {"*"}):
            raise ValueError("a salt is 64 hexadecimal digits")
        if any(size < 0 for size in limits.values()):
            raise ValueError("a limit is not negative")
        retention = float(state.get("retentionSeconds", 0))
        if retention < 0:
            raise ValueError("retentionSeconds is not negative")
        services = {tag: (int(s["bytes"]), float(s.get("retentionSeconds", 0))) for tag, s in state.get("services", {}).items()}
        if any(not TAG.fullmatch(tag) for tag in services):
            raise ValueError("a tag is 16 hexadecimal digits")
        if any(size < 0 or kept < 0 for size, kept in services.values()):
            raise ValueError("the bytes and retentionSeconds of a service are not negative")
        callers = state.get("callers")
        if callers is not None:
            callers = frozenset(callers)
            if any(not re.fullmatch("[0-9a-f]{48}", caller) for caller in callers):
                raise ValueError("a caller is 48 hexadecimal digits")
        when_full = state.get("whenFull", EVICT)
        if when_full not in (EVICT, STOP):
            raise ValueError("whenFull is evict or stop")
        before = {tag: kept for tag, (_, kept) in self.services.items()}
        self.limits, self.services, self.callers, self.when_full = limits, services, callers, when_full
        self._settle()
        # Last: from here on, a salt without a limit is emptied.
        self.quota.set_default_limit_bytes(0)
        shorter = retention and (not self.retention or retention < self.retention)
        # A part that is new or kept for less time than before is looked at now.
        shorter = shorter or any(kept and not 0 < before.get(tag, 0) <= kept for tag, (_, kept) in services.items())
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
        used = self._used()
        parts = self._parts(used)
        return {
            "supports": SUPPORTS,
            "startedAt": self.started_at,
            "scannedAt": self.scanned_at,
            "error": self.scan_error,
            # It tells the files of a model apart that shares less than its workspace, or keeps them for a shorter time.
            "scopes": True,
            "ready": self.quota.get_default_limit_bytes() is not None,
            "totalBytes": total,
            "freeBytes": free,
            "usedBytes": sum(used.values()),
            "servers": len(self._registry.all_instances()),
            "purging": sorted(self.pending),
            "speed": self.speed,
            "mounts": [{"node": node, **mount} for node, mount in sorted(self.mounts.items())],
            "salts": {salt: {"usedBytes": used.get(salt, 0), "limitBytes": self.limits.get(salt, 0)} for salt in {*used, *self.limits} if not self._tag_of(salt)},
            "services": {tag: {"usedBytes": parts[tag][0], "limitBytes": parts[tag][1]} for tag in self.services},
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
