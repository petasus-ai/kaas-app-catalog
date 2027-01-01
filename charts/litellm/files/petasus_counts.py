# How long the inputs are that the models get, for the console's overview of the cluster. LiteLLM loads it as a
# callback, and gives what it counts with its own metrics.
#
# LiteLLM's metrics have the tokens of all calls together, and a model's server counts by steps of its own. So for each
# call that went well this counts the call and the tokens of its input, by how long the input was:
#
#   petasus_input_requests_total   the calls
#   petasus_input_tokens_total     the tokens of their inputs, those from the cache too
#
# with the labels requested_model, as LiteLLM's metrics have it, and up_to: the step that the input is in, in tokens.
#
# Where a name chooses between two models by how hard the question is, LiteLLM counts the answer of a call by the one or
# by the other. So this counts it by both, with the labels requested_model, the name that was called, model, the one that
# has answered, chosen, the one that was to answer, and why that one did not: failed, slow, busy, skipped, as it had
# failed before, or length, as the call was too long for it. Where the chosen one has answered, why is empty:
#
#   petasus_chosen_requests_total   the calls that were answered
#
# No text, key or workspace is in them. Where it fails, the call goes on, and is not counted. Without the metrics of the
# gateway nobody reads them.
from litellm.integrations.custom_logger import CustomLogger

STEPS = [512 << n for n in range(9)]  # 512 to 131072


def warn(what):
    try:
        from litellm._logging import verbose_proxy_logger

        verbose_proxy_logger.warning("petasus_counts: %s", what, exc_info=True)
    except Exception:
        pass


def step(tokens):
    return next((str(s) for s in STEPS if tokens <= s), "+Inf")


WHY = {"ContextWindowExceededError": "length", "Timeout": "slow", "RateLimitError": "busy", "RouterRateLimitError": "skipped"}


def named(number, names):
    """Which of the names has LiteLLM's entry of this number."""
    from litellm.proxy.proxy_server import llm_router

    for name in names:
        if any((e.get("model_info") or {}).get("id") == number for e in llm_router.registry().deployments(name, source="named") or ()):
            return name
    return None


def chosen(kwargs):
    """Of a name that chooses the model of a call by how hard the question is: the name, the model that answered, the one
    that was chosen, and why that did not answer. None for any other call."""
    params = kwargs.get("litellm_params") or {}
    for name in ("litellm_metadata", "metadata"):
        found = params.get(name) or {}
        decision, model = found.get("routing_decision") or {}, found.get("deployment_model_name")
        if decision.get("router_model_name") and model:
            return decision["router_model_name"], model, model, ""
        # A call that went from the chosen one to another has the names that petasus_hooks noted and no decision. So has the
        # judge's own question, but that asked one of them by its name.
        others, asked = [*(found.get("petasus_pair") or ()), *(found.get("petasus_standby") or ())], found.get("original_model_group")
        if model and others and asked and asked not in others:
            # LiteLLM keeps the last few that failed.
            tried = [t for t in found.get("previous_models") or () if isinstance(t, dict)]
            failed = [(first, t.get("exception_type")) for t in tried if (first := named(t.get("deployment_id"), others)) and first != model]
            first, error = failed[0] if failed else ("", tried[0].get("exception_type") if tried else "RouterRateLimitError")
            return asked, model, first, WHY.get(str(error).rpartition(".")[2], "failed")
    return None


class Counts(CustomLogger):
    def __init__(self):
        super().__init__()
        self.requests = self.tokens = self.chosen = None
        try:
            from prometheus_client import REGISTRY, Counter

            # LiteLLM may read its configuration, and this file, again: a metric can be made once.
            known = getattr(REGISTRY, "petasus_counts", None)
            if known is None:
                labels = ["requested_model", "up_to"]
                known = REGISTRY.petasus_counts = (
                    Counter("petasus_input_requests", "The calls that were answered, by how many tokens their input had at the most.", labels),
                    Counter("petasus_input_tokens", "The tokens of their inputs.", labels),
                    Counter("petasus_chosen_requests", "The calls that were answered by a model that was chosen by how hard the question is.", ["requested_model", "model", "chosen", "why"]),
                )
            self.requests, self.tokens, self.chosen = known
        except Exception:
            warn("the lengths of the inputs are not counted")

    async def async_log_success_event(self, kwargs, response_obj, start_time, end_time):
        """LiteLLM calls it once for a call, a stream at its end."""
        try:
            call = kwargs.get("standard_logging_object") or {}
            model, tokens = call.get("model_group"), call.get("prompt_tokens")
            names = chosen(kwargs)
            if self.chosen is not None and names:
                self.chosen.labels(*names).inc()
            # A call of a name that is no model of the gateway's has no group.
            if self.requests is None or not model or not isinstance(tokens, int) or tokens <= 0:
                return
            labels = (model, step(tokens))
            self.requests.labels(*labels).inc()
            self.tokens.labels(*labels).inc(tokens)
        except Exception:
            warn("the length of an input is not counted")


handler = Counts()
