# LMCache's connector for vLLM (kv_connector_module_path), with two corrections, a limit and a measurement.
import hashlib
import os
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


def _scoped():
    """What comes behind each salt of the gateway where this model shares less than its workspace, or keeps it for a
    shorter time: who shares it, and the days. The keeper of charts/lmcache reads both of the files' names."""
    scope, days = os.environ.get("PETASUS_CACHE_SCOPE", ""), int(os.environ.get("PETASUS_CACHE_DAYS") or 0)
    if not scope and not days:
        return ""
    return f"-{hashlib.sha256(scope.encode()).hexdigest()[:16] if scope else '0' * 16}-{days}"


_SCOPE = _scoped()


FIRST_TOKEN = "petasus-first-token:"


class _Nothing(dict):
    """Keeps nothing."""

    def __setitem__(self, key, value):
        pass


class LMCacheMPConnector(connector.LMCacheMPConnector):
    """vLLM makes the scheduler's one last, after its workers have given the server their KV cache."""

    def __init__(self, vllm_config, role, kv_cache_config=None):
        super().__init__(vllm_config, role, kv_cache_config)
        if role.name == "SCHEDULER":
            petasus_lmcache_start.clear()
        # The requests that LMCache has looked for and that have no first token yet, by their IDs.
        self._petasus_waiting = {}

    def _get_or_create_request_tracker(self, request):
        tracker = super()._get_or_create_request_tracker(request)
        if not tracker.cache_salt:
            tracker.cache_salt = _OWN_SALT
        elif _SCOPE and not tracker.cache_salt.endswith(_SCOPE):
            tracker.cache_salt += _SCOPE
        if not request.num_output_tokens:
            self._petasus_waiting[request.request_id] = request
        return tracker

    # LMCache's server knows where a prompt came from, and vLLM when its first token was there. vLLM says so in a report
    # of blocks that has none, which an older server takes and forgets. What goes wrong here ends the measurement and
    # nothing else.
    def _petasus_report(self, requests):
        try:
            now, records = time.time(), []
            for request in requests:
                if request.num_output_tokens and self._petasus_waiting.pop(request.request_id, None) is not None:
                    waited = max(0, round((now - request.arrival_time) * 1000))
                    records.append(connector.RequestAllocationRecord(req_id=FIRST_TOKEN + request.request_id, new_block_ids=[], new_token_ids=[waited]))
            if records:
                self.scheduler_adapter.report_block_allocations(records)
        except Exception as error:
            self._petasus_waiting = _Nothing()
            connector.logger.warning("the time of the first token is not measured: %s", type(error).__name__)

    def build_connector_meta(self, scheduler_output):
        # The step before this one has given its tokens.
        if self._petasus_waiting:
            self._petasus_report(list(self._petasus_waiting.values()))
        return super().build_connector_meta(scheduler_output)

    def request_finished(self, request, block_ids):
        self._petasus_report([request])
        self._petasus_waiting.pop(request.request_id, None)
        return super().request_finished(request, block_ids)
