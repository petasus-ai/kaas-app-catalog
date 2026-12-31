# Three of LMCache's metrics, at a port of their own: the tokens that were found in the memory of the node and on the
# volume, for each workspace and model, and how fast the volume was read. LMCache's own endpoint has some sixty, and
# writes the salt of the workspace into them: with it the names of the files can be told apart. What is not named here
# is not shown, also what a later LMCache adds.
import hashlib

SHOWN = ("lmcache_mp_lookup_hit_l1_tokens", "lmcache_mp_lookup_hit_l2_tokens", "lmcache_mp_l2_load_throughput_GB_per_second")


def share(salt):
    """What the metrics have in place of the salt. ks-apiserver works out the same (pkg/models/aistorage)."""
    return hashlib.sha256(b"petasus-metrics:" + salt.encode()).hexdigest()[:16] if salt else ""


class Shown:
    """What Prometheus gets of all that is registered."""

    def __init__(self, registry):
        self.registry = registry

    def collect(self):
        for metric in self.registry.collect():
            if metric.name in SHOWN:
                yield metric


def count(bus):
    """Has the bus count for the three alone."""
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


def serve(port):
    from prometheus_client import REGISTRY, CollectorRegistry, start_http_server

    registry = CollectorRegistry()
    registry.register(Shown(REGISTRY))
    return start_http_server(port, registry=registry)
