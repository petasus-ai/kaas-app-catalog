# LMCache's connector for vLLM (kv_connector_module_path), with two corrections and a limit.
import secrets
import time

import lmcache.integration.vllm.kv_cache_group_edits as edits
import lmcache.integration.vllm.kv_cache_groups as groups
from lmcache.integration.vllm import mp_lookup_state

import petasus_lmcache_start

# LMCache 0.5.8, which vLLM 0.36.0 names, asks a group of the KV cache for what vLLM has only since then: without
# this vLLM does not start. LMCache 0.6.0 does the same as this.
_group_specs = groups.group_specs


def group_specs(group):
    specs = getattr(group, "kv_cache_specs", None)
    if isinstance(specs, dict) and not hasattr(group, "distinct_specs"):
        return list(dict.fromkeys(specs.values()))
    return _group_specs(group)


groups.group_specs = edits.group_specs = group_specs

import lmcache.integration.vllm.lmcache_mp_connector as connector  # noqa: E402

connector.group_specs = group_specs

# How long a request waits for its part of the cache, and for a while after one waited in vain. A server whose
# volume does not answer is well by its own account, and LMCache would let the request wait without end.
LOOKUP, LOOKUP_WHEN_SLOW, SLOW_FOR = 10.0, 0.5, 60.0
_slow_until = 0.0
_check = mp_lookup_state.LookupState.on_scheduler_check


def on_scheduler_check(self):
    global _slow_until
    expired = _check(self)
    if self.get_result() is not None:
        return expired
    now = time.monotonic()
    since = self.__dict__.setdefault("_petasus_since", now)
    if now - since > (LOOKUP_WHEN_SLOW if now < _slow_until else LOOKUP):
        if now >= _slow_until:
            connector.logger.warning("the AI storage has not answered for %.0f seconds: requests go on without it", LOOKUP)
        _slow_until = now + SLOW_FOR
        # The result is then 0: the model computes what the cache would have had.
        self.close()
    return expired


mp_lookup_state.LookupState.on_scheduler_check = on_scheduler_check


# A request that did not come by the gateway has no salt, and its cache would be open to every workspace's. It gets
# one that only this vLLM knows. No limit belongs to it, so what it leaves on the volume is deleted at once.
_OWN_SALT = secrets.token_hex(32)


class LMCacheMPConnector(connector.LMCacheMPConnector):
    """vLLM makes the scheduler's one last, after its workers have given the server their KV cache."""

    def __init__(self, vllm_config, role, kv_cache_config=None):
        super().__init__(vllm_config, role, kv_cache_config)
        if role.name == "SCHEDULER":
            petasus_lmcache_start.clear()

    def _get_or_create_request_tracker(self, request):
        tracker = super()._get_or_create_request_tracker(request)
        if not tracker.cache_salt:
            tracker.cache_salt = _OWN_SALT
        return tracker
