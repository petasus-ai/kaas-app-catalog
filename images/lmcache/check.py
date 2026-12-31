# Tests of charts/lmcache/files and of the LMCache part of charts/vllm/files, with the LMCache of the image and
# without a model or a GPU. make check-lmcache runs them.
import asyncio
import contextlib
import io
import os
import secrets
import socket
import sys
import tempfile
import time
import unittest
from types import SimpleNamespace
from unittest import mock

import httpx

import petasus_keeper as keeper
import petasus_lmcache_start as start
import petasus_metrics
import petasus_redact
import petasus_server
import petasus_speed
from lmcache.v1.distributed.api import ObjectKey, Tier
from lmcache.v1.distributed.key_codec import encode_fs_filename
from lmcache.v1.mp_coordinator.app import create_app
from lmcache.v1.mp_coordinator.config import MPCoordinatorConfig
from lmcache.v1.mp_coordinator.http_auth import CoordinatorAuthenticationConfig

A, B = secrets.token_hex(32), secrets.token_hex(32)
KEY = "the-coordinators-key"


def key(salt):
    return ObjectKey(chunk_hash=os.urandom(32), kv_rank=0x01000100, object_group_id=0, model_name="org/model", cache_salt=salt)


def store(directory, salt, size=1000, age=0.0, ending=".data"):
    k = key(salt)
    path = os.path.join(directory, encode_fs_filename(k).removesuffix(".data") + ending)
    with open(path, "wb") as f:
        f.write(b"x" * size)
    os.utime(path, (time.time() - age,) * 2)
    return k, path


class Keeper(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.top = tempfile.TemporaryDirectory()
        self.addCleanup(self.top.cleanup)
        self.path = os.path.join(self.top.name, "petasus-cache-aaaa")
        os.mkdir(self.path)

    @contextlib.asynccontextmanager
    async def app(self):
        with tempfile.NamedTemporaryFile("w") as file:
            file.write(KEY)
            file.flush()
            app = create_app(
                MPCoordinatorConfig(
                    eviction_check_interval=0.05,
                    eviction_ratio=0.5,
                    metrics_enabled=False,
                    extra_config={"controller_packages": ["petasus_keeper"], "disabled_controllers": ["FleetEvictionController"], "path": self.path, "scan_interval": 3600.0},
                ),
                http_authentication=CoordinatorAuthenticationConfig.from_sources([file.name]),
            )
        self.keeper = next(c for c in app.state.ctx.controllers.all() if isinstance(c, keeper.KeeperController))
        async with app.router.lifespan_context(app):
            async with httpx.AsyncClient(transport=httpx.ASGITransport(app), base_url="http://c", headers={"Authorization": f"Bearer {KEY}"}) as client:
                await self.until(lambda: self.keeper.scanned_at)
                yield client

    async def until(self, true):
        for _ in range(100):
            if true():
                return
            await asyncio.sleep(0.05)
        self.fail("it did not come to be")

    async def test_counts_what_is_there_and_deletes_nothing_before_the_limits(self):
        store(self.path, A), store(self.path, A), store(self.path, B, 500)
        async with self.app() as client:
            await asyncio.sleep(0.3)
            state = (await client.get("/petasus/state")).json()
            self.assertFalse(state["ready"])
            self.assertEqual({A: 2000, B: 500}, {salt: s["usedBytes"] for salt, s in state["salts"].items()})
            self.assertEqual(3, len(os.listdir(self.path)))
            # LMCache's own ways to the limits and to single files are closed: they have the salts in the address.
            for method, path in (("GET", "/quota"), ("PUT", f"/quota/{A}"), ("POST", "/cache/delete"), ("GET", "/cache/pins")):
                self.assertEqual(404, (await client.request(method, path, json={})).status_code, path)
            # A second look counts nothing twice, and one that a server reports as well neither.
            await self.keeper.scan()
            self.assertEqual(2500, (await client.get("/petasus/state")).json()["usedBytes"])

    async def test_only_who_has_the_key(self):
        async with self.app() as client:
            for headers in ({}, {"Authorization": "Bearer other"}):
                for method, path in (("GET", "/petasus/state"), ("PUT", "/petasus/state"), ("POST", "/petasus/speed"), ("GET", "/instances"), ("POST", "/events")):
                    answer = await client.request(method, path, json={"limits": {}}, headers={"Authorization": "", **headers})
                    self.assertEqual(401, answer.status_code, path)
            self.assertFalse(self.keeper.state()["ready"])

    async def test_a_wrong_state_changes_nothing(self):
        async with self.app() as client:
            for wrong in ({}, [], {"limits": {"../x": 1}}, {"limits": {A: -1}}, {"limits": {}, "purge": ["../x"]}, {"limits": {}, "retentionSeconds": -1}, {"limits": {A: "x"}}):
                self.assertEqual(400, (await client.put("/petasus/state", json=wrong)).status_code, wrong)
            self.assertFalse(self.keeper.state()["ready"])

    async def test_the_plan_takes_the_oldest_of_who_is_over(self):
        old, _ = store(self.path, A, age=900)
        store(self.path, A, age=10)
        store(self.path, B)
        gone, _ = store(self.path, "", age=5)
        async with self.app() as client:
            with mock.patch.object(self.keeper, "execute_evictions", mock.AsyncMock(return_value={})):
                self.assertEqual({}, self.keeper.compute_eviction_plan())
                self.assertEqual(200, (await client.put("/petasus/state", json={"limits": {A: 1500, B: 1500}})).status_code)
                # Who has no limit, as what has no salt, loses all.
                self.assertEqual({A: [old], "": [gone]}, self.keeper.compute_eviction_plan())

    async def test_retention_and_unfinished_files(self):
        store(self.path, A, age=100)
        _, kept = store(self.path, A)
        store(self.path, A, age=7200, ending=".tmp")
        _, writing = store(self.path, A, ending=".tmp")
        other = os.path.join(self.path, "notes.txt")
        open(other, "w").close()
        async with self.app() as client:
            await client.put("/petasus/state", json={"limits": {A: 10**9}, "retentionSeconds": 50})
            await self.until(lambda: len(os.listdir(self.path)) == 3)
            self.assertEqual({kept, writing, other}, {os.path.join(self.path, n) for n in os.listdir(self.path)})
            self.assertEqual(1000, self.keeper.state()["usedBytes"])

    async def test_purge(self):
        store(self.path, A), store(self.path, A, ending=".tmp")
        _, kept = store(self.path, B)
        async with self.app() as client:
            await client.put("/petasus/state", json={"limits": {B: 10**9}, "purge": [A]})
            await self.until(lambda: not self.keeper.pending)
            self.assertEqual([os.path.basename(kept)], os.listdir(self.path))
            await client.put("/petasus/state", json={"limits": {B: 10**9}, "purge": ["*"]})
            await self.until(lambda: not self.keeper.pending)
            self.assertEqual([], os.listdir(self.path))

    async def test_purge_goes_on_until_all_is_gone(self):
        store(self.path, A)
        async with self.app() as client:
            with mock.patch.object(keeper.os, "unlink", side_effect=PermissionError(13, "no")):
                await client.put("/petasus/state", json={"limits": {}, "purge": [A]})
                await asyncio.sleep(0.3)
                self.assertEqual([A], (await client.get("/petasus/state")).json()["purging"])

    async def test_the_cache_of_another_key_goes(self):
        for name in ("petasus-cache-bbbb", "petasus-cache-plain", "lost+found"):
            os.mkdir(os.path.join(self.top.name, name))
        store(os.path.join(self.top.name, "petasus-cache-bbbb"), A)
        async with self.app():
            self.assertEqual(["lost+found", "petasus-cache-aaaa"], sorted(os.listdir(self.top.name)))

    async def test_the_speed_test_needs_servers_and_room(self):
        async with self.app() as client:
            self.assertEqual(409, (await client.post("/petasus/speed", json={})).status_code)
            self.assertEqual(400, (await client.post("/petasus/speed", json={"bytes": "x"})).status_code)
            await client.post("/instances", json={"instance_id": "n1", "ip": "127.0.0.1", "http_port": 1})
            self.assertEqual(507, (await client.post("/petasus/speed", json={"bytes": 2**40})).status_code)
            self.assertEqual(202, (await client.post("/petasus/speed", json={"bytes": 2**24})).status_code)
            await self.until(lambda: not self.keeper.speed["running"])
            self.assertEqual("the server did not answer: ConnectError", self.keeper.speed["nodes"][0]["error"])


class Server(unittest.TestCase):
    def test_no_tokens_leave_and_one_key_opens_the_http_port(self):
        from lmcache.v1.mp_coordinator.cache_events import CacheEventSubscriber
        from lmcache.v1.mp_observability.event import EventType
        from lmcache.v1.multiprocess.http_auth import HTTPAuthenticationConfig
        from lmcache.v1.multiprocess.modules.management import ManagementModule
        from lmcache.v1.multiprocess.request_handler import get_request_handler_options

        petasus_server.patch()
        # A model server cannot empty the memory that all of them share. The server still takes the request.
        manager = SimpleNamespace(_ctx=mock.Mock(), _clear_lock=contextlib.nullcontext())
        self.assertIsNone(ManagementModule.clear(manager, force=True))
        manager._ctx.storage_manager.clear.assert_not_called()
        self.assertIsNotNone(get_request_handler_options(ManagementModule.clear))
        events = CacheEventSubscriber(mock.Mock(), "i", 1).get_subscriptions()
        self.assertNotIn(EventType.MP_TOKENS, events)
        self.assertIn(EventType.L2_KEYS_STORED, events)
        with tempfile.TemporaryDirectory() as d:
            files = []
            for name in ("coordinator", "engine"):
                files.append(os.path.join(d, name))
                with open(files[-1], "w") as f:
                    f.write(name + "-key")
            config = HTTPAuthenticationConfig.from_sources(files)
            self.assertTrue(config.accepts_authorization_header("Bearer coordinator-key"))
            self.assertFalse(config.accepts_authorization_header("Bearer engine-key"))
            with self.assertRaises(ValueError):
                HTTPAuthenticationConfig.from_sources(files[:1])


class Metrics(unittest.TestCase):
    def test_three_metrics_and_no_salt(self):
        from lmcache.v1.mp_observability.config import ObservabilityConfig
        from lmcache.v1.mp_observability.event import Event, EventType
        from lmcache.v1.multiprocess import server

        with contextlib.closing(socket.create_server(("127.0.0.1", 0))) as free:
            port = free.getsockname()[1]
        petasus_server.add_metrics(port)
        # As with --disable-metrics.
        bus = server.init_observability(ObservabilityConfig(metrics_enabled=False))
        for salt, l1, l2 in ((A, 512, 256), (A, 0, 256), (B, 1024, 0)):
            bus.publish(Event(EventType.MP_LOOKUP_PREFETCH_END, metadata={
                "requested_tokens": 4096, "hit_tokens": l1 + l2, "l1_hit_tokens": l1, "l2_hit_tokens": l2, "model_name": "/models/m", "cache_salt": salt}))
        about = {"request_id": 1, "adapter_index": 0, "l2_name": "fs"}
        bus.publish(Event(EventType.L2_LOAD_TASK_SUBMITTED, metadata={**about, "total_bytes": 10**9}))
        time.sleep(0.05)
        bus.publish(Event(EventType.L2_LOAD_TASK_COMPLETED, metadata=about))
        bus.stop()
        text = httpx.get(f"http://127.0.0.1:{port}/metrics").text
        for salt in (A, B):
            self.assertNotIn(salt, text)
            self.assertNotIn(salt[:16], text)
        values = {}
        for line in text.splitlines():
            if not line.startswith("#"):
                name, value = line.rsplit(" ", 1)
                values[name] = float(value)
        self.assertEqual({"lmcache_mp_lookup_hit_l1_tokens_total", "lmcache_mp_lookup_hit_l2_tokens_total", *(
            f"lmcache_mp_l2_load_throughput_GB_per_second_{part}" for part in ("bucket", "sum", "count"))}, {name.split("{")[0] for name in values})

        def of(tier, salt):
            # The labels in any order, and those that OpenTelemetry adds.
            return [v for n, v in values.items() if tier in n and f'share="{petasus_metrics.share(salt)}"' in n and 'model_name="/models/m"' in n]

        self.assertEqual([[512.0], [512.0], [1024.0], [0.0]], [of("hit_l1", A), of("hit_l2", A), of("hit_l1", B), of("hit_l2", B)])
        speed = [v for n, v in values.items() if "GB_per_second_sum" in n]
        self.assertEqual(1, len(speed))
        self.assertTrue(0 < speed[0] <= 20, speed)

    def test_the_share_is_what_ks_apiserver_works_out(self):
        self.assertEqual("49f8dd22c43a5a3a", petasus_metrics.share("a" * 64))
        self.assertEqual("", petasus_metrics.share(""))


class Redact(unittest.TestCase):
    def test_salts(self):
        out = io.StringIO()
        petasus_redact.Redacted(out).write(f"failed to store /volume/m@0x1@0@{B}@{A}.data")
        self.assertEqual(f"failed to store /volume/m@0x1@0@{B[:6]}...@{A[:6]}....data", out.getvalue())


class Speed(unittest.TestCase):
    def mount(self, line):
        with tempfile.NamedTemporaryFile("w") as table:
            table.write("overlay / overlay rw 0 0\n" + line + "\n")
            table.flush()
            return petasus_speed.mount_of("/volume/x", table.name)

    def test_how_it_is_connected(self):
        for line, want in {
            "10.0.0.1:/share /volume nfs4 rw,vers=4.2,proto=rdma,port=20049 0 0": ("nfs4", "rdma"),
            "10.0.0.1:/share /volume nfs rw,proto=tcp6 0 0": ("nfs", "tcp"),
            "10.0.0.1@o2ib1:/fs /volume lustre rw 0 0": ("lustre", "rdma"),
            "10.0.0.1@tcp:/fs /volume lustre rw 0 0": ("lustre", "tcp"),
            "weka /volume wekafs rw 0 0": ("wekafs", ""),
            "10.0.0.1:/share /volumes nfs4 rw,proto=rdma 0 0": ("overlay", ""),
        }.items():
            self.assertEqual({"fileSystem": want[0], "transport": want[1]}, self.mount(line), line)

    def test_write_read_clean(self):
        with tempfile.TemporaryDirectory() as d:
            for step in ("write", "read"):
                self.assertGreater(petasus_speed.measure(d, "n", step, 2 * petasus_speed.BLOCK, 2)["bytesPerSecond"], 0)
            self.assertEqual(2, len(os.listdir(d)))
            self.assertEqual({}, petasus_speed.measure(d, "n", "clean", 0, 2))
            self.assertEqual([], os.listdir(d))
            with self.assertRaises(RuntimeError):
                petasus_speed.measure(d, "n", "read", petasus_speed.BLOCK, 1)


class Start(unittest.TestCase):
    CONFIG = '--kv-transfer-config={"kv_connector_extra_config":{"lmcache.mp.host":"tcp://127.0.0.1","lmcache.mp.port":1}}'

    def setUp(self):
        key = mock.patch.dict(os.environ, {"LMCACHE_API_KEY": "k"})
        key.start()
        self.addCleanup(key.stop)

    def test_without_a_key_it_does_not_wait(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.object(start, "MARK", os.path.join(d, "mark")), mock.patch.object(start, "answers") as answers:
            del os.environ["LMCACHE_API_KEY"]
            args, why = start.arguments(["m", self.CONFIG, "--x"])
            self.assertEqual(["m", "--x"], args)
            self.assertIn("no key", why)
            answers.assert_not_called()

    def test_without_the_server_or_after_a_failed_start(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.object(start, "MARK", os.path.join(d, "mark")):
            self.assertEqual((["m"], ""), start.arguments(["m"]))
            with mock.patch.object(start, "answers", return_value=True) as answers:
                self.assertEqual((["m", self.CONFIG, "--x"], ""), start.arguments(["m", self.CONFIG, "--x"]))
                answers.assert_called_once_with("tcp://127.0.0.1:1")
                open(start.MARK, "w").close()
                args, why = start.arguments(["m", self.CONFIG, "--x"])
                self.assertEqual(["m", "--x"], args)
                self.assertIn("did not take", why)
                start.clear()
                start.clear()
            with mock.patch.object(start, "answers", return_value=False):
                self.assertEqual(["m", "--x"], start.arguments(["m", self.CONFIG, "--x"])[0])

    def test_the_mark(self):
        with tempfile.TemporaryDirectory() as d, mock.patch.object(start, "MARK", os.path.join(d, "mark")), mock.patch.object(os, "execvp") as run:
            for there in (True, False):
                with mock.patch.object(start, "answers", return_value=there), mock.patch.object(sys, "argv", ["x", "m", self.CONFIG]), contextlib.redirect_stderr(io.StringIO()):
                    start.main()
                self.assertEqual(there, os.path.exists(start.MARK))
                start.clear()
            self.assertEqual(["vllm", "serve", "m"], run.call_args.args[1])


class Connector(unittest.TestCase):
    def setUp(self):
        import petasus_lmcache

        self.module = petasus_lmcache

    def test_a_lookup_that_does_not_end(self):
        state = self.module.mp_lookup_state.LookupState(SimpleNamespace(request_id="r"), {"u": mock.Mock()}, tp_size=1, tokens_per_chunk=256, timeout=30, blocking_lookup=False)
        now = [100.0]
        with mock.patch.object(self.module, "_check", return_value=[]), mock.patch.object(self.module.time, "monotonic", lambda: now[0]):
            state.on_scheduler_check()
            now[0] += 9
            state.on_scheduler_check()
            self.assertIsNone(state.get_result())
            now[0] += 2
            state.on_scheduler_check()
            self.assertEqual(0, state.get_result())
            # The next ones wait for less, for a while.
            state = self.module.mp_lookup_state.LookupState(SimpleNamespace(request_id="s"), {"u": mock.Mock()}, tp_size=1, tokens_per_chunk=256, timeout=30, blocking_lookup=False)
            state.on_scheduler_check()
            now[0] += 1
            state.on_scheduler_check()
            self.assertEqual(0, state.get_result())

    def test_a_request_without_a_salt_shares_nothing(self):
        for salt, want in (("", self.module._OWN_SALT), (A, A)):
            with mock.patch.object(self.module.connector.LMCacheMPConnector, "_get_or_create_request_tracker", return_value=SimpleNamespace(cache_salt=salt)):
                instance = object.__new__(self.module.LMCacheMPConnector)
                tracker = instance._get_or_create_request_tracker(None)
            self.assertEqual(want, tracker.cache_salt)
        self.assertRegex(self.module._OWN_SALT, "^[0-9a-f]{64}$")


if __name__ == "__main__":
    unittest.main()
