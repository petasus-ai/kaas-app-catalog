# Starts LMCache's server with what it has no setting for. A name that is no longer there stops the start: a
# server without these would give away what people asked.
import functools
import os
import sys

import petasus_metrics
import petasus_redact
import petasus_speed


def patch():
    from lmcache.v1.mp_coordinator.cache_events import CacheEventSubscriber
    from lmcache.v1.mp_observability.event import EventType
    from lmcache.v1.multiprocess.http_auth import HTTPAuthenticationConfig
    from lmcache.v1.multiprocess.modules.management import ManagementModule

    # The tokens of every question would go to the coordinator with each stored chunk. Nobody needs them there.
    subscriptions = CacheEventSubscriber.get_subscriptions
    tokens = EventType.MP_TOKENS

    def without_tokens(self):
        wanted = dict(subscriptions(self))
        del wanted[tokens]
        return wanted

    CacheEventSubscriber.get_subscriptions = without_tokens

    # LMCache takes each key at both ports. A model server has the second one, and with it could list and delete
    # what others stored: the HTTP port takes the first alone, which is the coordinator's.
    from_key_files = HTTPAuthenticationConfig.from_key_files.__func__

    def first_key(cls, key_files):
        if len(key_files) != 2:
            raise ValueError("two key files are needed: the coordinator's, then the model servers'")
        return from_key_files(cls, key_files[:1])

    HTTPAuthenticationConfig.from_sources = classmethod(first_key)

    # A model server may ask to forget what is in the memory, which is everybody's. The coordinator deletes.
    clear = ManagementModule.clear

    @functools.wraps(clear)
    def keep(self, force=False):
        return None

    ManagementModule.clear = keep


def add_metrics(port):
    """LMCache's own are off (--disable-metrics), as they have the salts in them."""
    from lmcache.v1.multiprocess import server

    init = server.init_observability

    @functools.wraps(init)
    def with_metrics(*args, **kwargs):
        bus = init(*args, **kwargs)
        petasus_metrics.count(bus)
        petasus_metrics.serve(port)
        return bus

    server.init_observability = with_metrics


def add_speed_test():
    """The coordinator asks for it at the HTTP port, with its key."""
    from fastapi import HTTPException

    from lmcache.v1.multiprocess.http_server import app

    directory, node = os.environ["PETASUS_VOLUME"], os.environ["PETASUS_NODE"]

    @app.post("/petasus/speed")
    def speed(body: dict):
        step, size, threads = body.get("step"), body.get("bytes", 0), body.get("threads", 16)
        if step not in ("write", "read", "clean") or not isinstance(size, int) or not isinstance(threads, int) or not 1 <= threads <= 64:
            raise HTTPException(status_code=400, detail="step is write, read or clean, and threads 1 to 64")
        try:
            return {"node": node, **petasus_speed.mount_of(directory), **petasus_speed.measure(directory, node, step, size, threads)}
        except (OSError, RuntimeError) as error:
            return {"node": node, "error": getattr(error, "strerror", None) or str(error)}


def main():
    petasus_redact.install()
    # Files that the server's own user reads, and nobody else who gets at the volume.
    os.umask(0o077)
    os.makedirs(os.environ["PETASUS_VOLUME"], exist_ok=True)
    # A key in the environment would count at the HTTP port too.
    for name in ("LMCACHE_API_KEY", "LMCACHE_API_KEY_FILE"):
        os.environ.pop(name, None)
    patch()
    if os.environ.get("PETASUS_METRICS_PORT"):
        add_metrics(int(os.environ["PETASUS_METRICS_PORT"]))
    add_speed_test()
    from lmcache.cli.main import main as lmcache

    lmcache(["server", *sys.argv[1:]])


if __name__ == "__main__":
    main()
