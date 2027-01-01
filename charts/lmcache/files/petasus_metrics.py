# Three of LMCache's metrics, at a port of their own: the tokens that were found in the memory of the node and on the
# volume, for each workspace and model, and how fast the volume was read. A fourth is made here: how long requests
# waited for their first token, by where most of their prompt came from. LMCache's own endpoint has some sixty, and
# writes the salt of the workspace into them: with it the names of the files can be told apart. What is not named here
# is not shown, also what a later LMCache adds.
import hashlib
import threading
from collections import OrderedDict

FIRST_TOKEN = "petasus_first_token_seconds"
SHOWN = (FIRST_TOKEN, "lmcache_mp_lookup_hit_l1_tokens", "lmcache_mp_lookup_hit_l2_tokens", "lmcache_mp_l2_load_throughput_GB_per_second")


# The tags of the services that have a part of their own (petasus_server.py).
services = frozenset()


def share(salt):
    """What the metrics have in place of the salt. ks-apiserver works out the same (pkg/models/aistorage). Of a service
    with a part of its own it is made of its tag: whoever calls it, its numbers are one."""
    # What is behind the salt says who in the workspace shares it. The metrics are of the workspace, or of the service.
    salt = salt.partition("-")[0]
    salt = salt[48:] if salt[48:] in services else salt
    return hashlib.sha256(b"petasus-metrics:" + salt.encode()).hexdigest()[:16] if salt else ""


# How long a prompt is, by the most tokens of each class: a long one is waited for longer wherever it comes from, so
# that only alike ones can be compared.
LENGTHS = (2048, 8192, 32768)
SECONDS = (0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 1, 1.25, 1.5, 2, 2.5, 3, 4, 5, 7.5, 10, 15, 20, 30, 60)
# What vLLM says of a request's first token comes as the report of no blocks (charts/vllm/files/petasus_lmcache.py).
REPORT = "petasus-first-token:"
# A request that never gets its first token is forgotten after so many others.
MOST_WAITING = 20000


def length_of(tokens):
    return next((str(most) for most in LENGTHS if tokens <= most), "more")


def source_of(found):
    """Where most of a prompt came from: gpu, memory, volume, or computed where more than half was found nowhere."""
    prompt, gpu = found.get("prompt_tokens", 0), found.get("engine_hit_tokens", 0)
    outside = max(0, found.get("apc_covered_tokens", 0) + found.get("hit_tokens", 0) - gpu)
    # What is in the memory is the beginning, and what the volume has follows it.
    volume = min(found.get("l2_hit_tokens", 0), outside)
    if 2 * (gpu + outside) < prompt:
        return "computed"
    tokens = {"gpu": gpu, "memory": outside - volume, "volume": volume}
    return max(tokens, key=tokens.get)


class FirstTokens:
    """Brings together what the server found of a request and when vLLM had its first token."""

    def __init__(self, registry=None):
        from prometheus_client import REGISTRY, Histogram

        self._waiting, self._lock = OrderedDict(), threading.Lock()
        self._seconds = Histogram(
            FIRST_TOKEN,
            "Time from the arrival of a request at vLLM to its first token, by where most of its prompt came from",
            ["model_name", "share", "source", "prompt"],
            buckets=SECONDS,
            registry=registry or REGISTRY,
        )

    def get_subscriptions(self):
        from lmcache.v1.mp_observability.event import EventType

        return {EventType.MP_LOOKUP_PREFETCH_END: self.found, EventType.MP_VLLM_BLOCK_ALLOCATION: self.reported}

    def found(self, event):
        about = event.metadata
        if not about.get("prompt_tokens"):
            return
        labels = (about.get("model_name", ""), share(about.get("cache_salt", "")), source_of(about), length_of(about["prompt_tokens"]))
        with self._lock:
            self._waiting[event.session_id] = labels
            while len(self._waiting) > MOST_WAITING:
                self._waiting.popitem(last=False)

    def reported(self, event):
        for record in event.metadata.get("records", []):
            if record.req_id.startswith(REPORT) and record.new_token_ids:
                with self._lock:
                    labels = self._waiting.pop(record.req_id.removeprefix(REPORT), None)
                if labels:
                    self._seconds.labels(*labels).observe(record.new_token_ids[0] / 1000)


class Shown:
    """What Prometheus gets of all that is registered."""

    def __init__(self, registry):
        self.registry = registry

    def collect(self):
        for metric in self.registry.collect():
            if metric.name in SHOWN:
                yield metric


def count(bus):
    """Has the bus count for these alone."""
    from lmcache.v1.mp_observability.otel_init import init_otel_metrics
    from lmcache.v1.mp_observability.subscribers.metrics import L2ThroughputSubscriber, LookupMetricsSubscriber, lookup

    attributes = lookup._lookup_attrs

    def without_salt(event):
        kept = attributes(event)
        kept["share"] = share(kept.pop("cache_salt", ""))
        return kept

    lookup._lookup_attrs = without_salt
    init_otel_metrics(start_http_server=False)
    bus.register_subscriber(LookupMetricsSubscriber())
    bus.register_subscriber(L2ThroughputSubscriber())
    first = FirstTokens()
    for event, take in first.get_subscriptions().items():
        bus.subscribe(event, take)


def serve(port):
    from prometheus_client import REGISTRY, CollectorRegistry, start_http_server

    registry = CollectorRegistry()
    registry.register(Shown(REGISTRY))
    return start_http_server(port, registry=registry)
