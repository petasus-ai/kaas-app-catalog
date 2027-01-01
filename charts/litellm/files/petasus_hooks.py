# What the gateway does to a call before a model's server gets it. LiteLLM loads it as a callback, after
# petasus_errors and before what looks at the texts, as it settles which model answers.
#
#   the salt        vLLM lets calls with the same cache_salt share its KV cache, and a part of a prompt that is in
#                   the cache is answered sooner. So each workspace has a salt of its own, and learns nothing of
#                   what others have asked. What the caller sends of the kind is taken away. A service with a part
#                   of its own of the AI storage has one for each workspace that calls it (petasus_cache_tag in its
#                   model_info).
#   the class       Where several calls wait, a model answers those of a realtime key first and those of a batch key
#                   last (petasus_class in the key's metadata). vLLM has it as the priority of a call, and refuses one
#                   unless it was started for that (petasus_priority in the model_info). A caller's own is taken away.
#   the replica     Calls of one conversation go to the same pod of a model with several, whose cache has the
#                   beginning. Where the caller names no conversation, it is known by how it begins.
#   the limit       A key whose tokens of the month are used up may go on with a smaller model for some more, where
#                   its workspace has chosen that (petasus_overflow in the key's metadata).
#   the end         A model that has ended is answered by its successor, or refused with the successor's name
#                   (petasus_end in its model_info).
#   the stop        A model or a group whose workspace has stopped its calls refuses them, until it is opened again
#                   (halted in the petasus_end of its model_info). Such a call is a request of the day in LiteLLM's
#                   numbers, and not one that failed.
#   the rest        A model that its project lets rest has given its GPUs back and has no servers (rests in the
#                   petasus_end of its model_info). Its calls are refused with the time that a start takes, and written
#                   down where the console's controller finds them, which starts it. Each call of a model is written down
#                   there, so that the controller knows since when it has none. In LiteLLM's numbers the refused ones are
#                   as those of a stop.
#   the length      Of the two models that a name chooses between by how hard the question is, one answers what is
#                   too long for the other.
#   the stand-ins   Where the chosen one of them fails, or takes too long to begin, the other answers, and after it the
#                   models that the name has for that (petasus_standby in its model_info).
#
# Where a part fails:
#   the salt        The call is refused. It never goes to a vLLM server without one.
#   the class       The call waits as any other.
#   the replica     Any pod answers, only slower.
#   the limit       The model that was asked for answers: LiteLLM's own budget still ends the key's calls. But a
#                   smaller model that the key may not call, or of which that cannot be found out, never answers.
#   the end         The call goes to the entry of the model, which leads nowhere once it has ended.
#   the stop        As at the end: the entry leads nowhere. In the numbers of the day the calls have failed then.
#   the rest        The call is refused and told that it starts nothing. The controller then lets no model rest for want
#                   of calls, and starts those that do. One that rests at set times starts at their end.
#   the length      The call is refused as too long.
#   the stand-ins   The call fails with the chosen model.
#
# It keeps nothing between calls, so any number of gateways may run. No salt and no text goes to a log.
import email.utils
import hashlib
import hmac
import json
import math
import os
import re
import secrets
from datetime import datetime, timezone

from litellm.integrations.custom_logger import CustomLogger

KEY = os.environ.get("PETASUS_CACHE_SALT_KEY", "")
SALT, TENANT, VLLM = "cache_salt", "x-tenant-id", "hosted_vllm"
# What vLLM hands to the part that moves its KV cache between servers and stores: settings of LMCache, and the
# addresses of other servers. None of it is a caller's to say.
TRANSFER = "kv_transfer_params"
# The APIs that carry a salt to vLLM, by LiteLLM's names. A vLLM server gets no call of another one, but for a
# model whose administrator says that it may share its cache (petasus_shared_cache in its model_info).
SALTED = {"acompletion", "atext_completion", "aresponses", "anthropic_messages", "aembedding", "aimage_generation"}
# The priority of a call by the class of its key: vLLM begins with the smallest, and a call without one has 0.
PRIORITY = "priority"
CLASSES = {"realtime": -10, "batch": 10}
# Those that a smaller model can answer.
TEXT = {"acompletion", "atext_completion", "aresponses", "anthropic_messages"}
# Where the notes for the headers of the answer are, in the metadata of the call.
ASKED, WHY, PAIR, STANDBY = "petasus_asked_model", "petasus_replaced", "petasus_pair", "petasus_standby"
REMOVED = "removed: it has the salt of the workspace's cache"
LONG, TOO_LONG = "context_window_fallbacks", "ContextWindowExceededError"
FALLBACKS = ("fallbacks", LONG, "content_policy_fallbacks")
# The user of the key with which the console's controller tries the models (keys.py).
REGISTRATION = "petasus-registration"
# What is said of a start in seconds, where none was measured yet, and at the least.
UNKNOWN_START, SHORTEST_START = 300, 10


def warn(what):
    try:
        from litellm._logging import verbose_proxy_logger

        verbose_proxy_logger.warning("petasus_hooks: %s", what, exc_info=True)
    except Exception:
        pass


def metadata(data):
    """LiteLLM's own metadata of a call, which has the key and the team. Where a caller may give some too, it is
    under metadata, and LiteLLM's under litellm_metadata."""
    for name in ("litellm_metadata", "metadata"):
        if isinstance(data.get(name), dict):
            return data[name]
    return {}


# The salt


def cleaned(data):
    """Takes away what a caller says of the cache and of the tenant, in each place that LiteLLM passes on."""
    for body in (data, data.get("extra_body")):
        if not isinstance(body, dict):
            continue
        body.pop(SALT, None)
        body.pop(TRANSFER, None)
        body.pop(PRIORITY, None)
        extra = body.get("vllm_xargs")
        if isinstance(extra, dict) and TRANSFER in extra:
            # vLLM keeps both in one place.
            body["vllm_xargs"] = {k: v for k, v in extra.items() if k != TRANSFER}
        ext = body.get("nvext")
        if isinstance(ext, dict):
            # Dynamo's, which it takes before cache_salt.
            if SALT in ext:
                body["nvext"] = {k: v for k, v in ext.items() if k != SALT}
        elif ext is not None:
            del body["nvext"]
    specific = data.get("provider_specific_header")
    for holder, name in ((data, "extra_headers"), (data, "headers"), (specific, "extra_headers")):
        headers = holder.get(name) if isinstance(holder, dict) else None
        if isinstance(headers, dict) and any(str(k).lower() == TENANT for k in headers):
            holder[name] = {k: v for k, v in headers.items() if str(k).lower() != TENANT}


def parts(data):
    """The parts of the messages that are not plain text, one by one."""
    todo = [data.get("messages"), data.get("input")]
    while todo:
        value = todo.pop()
        if isinstance(value, list):
            todo += [v for v in value if isinstance(v, (dict, list))]
        elif isinstance(value, dict):
            yield value
            todo += [v for v in (value.get("content"), value.get("output")) if isinstance(v, list)]


def salt_of(meta):
    """The salt of the workspace, or of a key that belongs to none. Nobody can compute it without KEY. A call of
    which neither is known shares its cache with no other.

    The console's controller computes the same, to find what a workspace has in the store of the KV cache: with
    another way to a salt it would take all of it for that of nobody. images/litellm/hooks.py has a fixed pair."""
    if len(KEY) < 32:
        raise RuntimeError("PETASUS_CACHE_SALT_KEY is missing or too short")
    team, key = meta.get("user_api_key_team_id"), meta.get("user_api_key_hash")
    if team:
        who = f"team {team}"
    elif key:
        who = f"key {key}"
    else:
        return secrets.token_hex(32)
    return hmac.new(KEY.encode(), who.encode(), hashlib.sha256).hexdigest()


def tagged(salt, info):
    """The salt of a call of a service whose part of the AI storage is its own: it ends with the tag of the service,
    by which the keeper of the storage counts what is of it (charts/lmcache/files/petasus_keeper.py). The beginning
    is of the workspace, which 48 digits tell from every other one as well."""
    tag = info.get("petasus_cache_tag") if isinstance(info, dict) else None
    return salt[:48] + tag if isinstance(tag, str) and re.fullmatch("[0-9a-f]{16}", tag) else salt


def priority_of(kwargs, kind):
    """The priority of a sending, or None: that of its key's class, for a model that goes by it."""
    info = kwargs.get("model_info")
    if kind not in TEXT or not isinstance(info, dict) or info.get("petasus_priority") is not True:
        return None
    key = metadata(kwargs).get("user_api_key_metadata")
    return CLASSES.get(str(key.get("petasus_class"))) if isinstance(key, dict) else None


def salted(kwargs, call_type):
    """Gives a sending to a vLLM server its salt, and the priority of its key. It returns what LiteLLM is to send."""
    cleaned(kwargs)
    if kwargs.get("custom_llm_provider") != VLLM and not str(kwargs.get("model") or "").startswith(VLLM + "/"):
        return kwargs
    kind = getattr(call_type, "value", call_type)
    if kind not in SALTED:
        info = kwargs.get("model_info")
        if isinstance(info, dict) and info.get("petasus_shared_cache") is True:
            return kwargs
        raise RuntimeError(f"a call of {kind} carries no salt")
    body = kwargs.get("extra_body")
    own = {SALT: tagged(salt_of(metadata(kwargs)), kwargs.get("model_info"))}
    priority = priority_of(kwargs, kind)
    if priority is not None:
        own[PRIORITY] = priority
    return {**kwargs, "extra_body": {**(body if isinstance(body, dict) else {}), **own}}


def forget(kwargs):
    """Takes the salt out of what LiteLLM gives to its loggers: Langfuse would keep it with each trace. The call is
    over by then, and these parts were made for it alone, so they are changed where they are: some loggers get
    copies that share them."""
    args = kwargs.get("additional_args")
    body = args.get("complete_input_dict") if isinstance(args, dict) else None
    if isinstance(body, str) and SALT in body:
        args["complete_input_dict"] = REMOVED
    params = kwargs.get("optional_params")
    raw = kwargs.get("raw_request_typed_dict")
    for holder in (kwargs, params, body, raw.get("raw_request_body") if isinstance(raw, dict) else None):
        for part in (holder, holder.get("extra_body")) if isinstance(holder, dict) else ():
            if isinstance(part, dict):
                part.pop(SALT, None)


# The model


def entries(model):
    """LiteLLM's entries of a model."""
    from litellm.proxy.proxy_server import llm_router

    if llm_router is None or not isinstance(model, str):
        return ()
    return llm_router.registry().deployments(model, source="named") or ()


def end_of(model):
    """What the platform has written on a model that ends, or None. While the version of a model changes it has several
    entries, and they are not written at once: it has ended when one of them says so."""
    ends = [end for e in entries(model) if isinstance(end := (e.get("model_info") or {}).get("petasus_end"), dict) and end.get("at")]
    return next((end for end in ends if end.get("ended") is True), ends[0] if ends else None)


def told(model, mark):
    """What the platform has written on a model under one of the marks of its petasus_end. One entry that says so is
    enough, while the others go or come back."""
    ends = ((e.get("model_info") or {}).get("petasus_end") for e in entries(model))
    return next((end[mark] for end in ends if isinstance(end, dict) and end.get(mark)), None)


def refusal(text, why, metric):
    """A call refused on purpose. petasus_errors adds the code, and the log and the page of failed requests know it by the
    message (ON_PURPOSE) and by the class in the metrics, which is LiteLLM's label exception_class. A database that is
    away is a ProxyException with the status 503 too."""
    from litellm.proxy._types import ProxyException

    error = ProxyException(message=text, type=why, param="model", code=503)
    error.prometheus_exception_class_name = metric
    return error


def not_halted(model):
    """Refuses a call of a model whose workspace has stopped its calls (pkg/modelregistrar/halts.go of the console)."""
    if told(model, "halted") is True:
        raise refusal(f"The service {model} was stopped by its workspace for now.", "service_halted", "ServiceHalted")


def guard():
    """petasus_guard, which has a database for what the gateways tell the console."""
    from litellm.proxy.proxy_server import app

    return getattr(app.state, "petasus_guard", None)


def noted(model, user):
    """Writes down that someone calls a model. The console's controller tries each model every few minutes, which is no
    use of it."""
    there = guard()
    if there is not None and there.store is not None and user != REGISTRATION and entries(model):
        there.store.calls[model] = None


def moment(text):
    return datetime.fromisoformat(text.replace("Z", "+00:00"))


def start_takes(rests, now=None):
    """The seconds until a model that rests, or has just been started, is expected to answer."""
    takes = rests.get("start")
    takes = float(takes) if isinstance(takes, (int, float)) and not isinstance(takes, bool) and takes > 0 else float(UNKNOWN_START)
    if rests.get("woken"):
        takes -= ((now or datetime.now(timezone.utc)) - moment(rests["woken"])).total_seconds()
    return max(math.ceil(takes), SHORTEST_START)


async def not_resting(model, auth):
    """Refuses a call of a model that rests (pkg/modelregistrar/rests.go of the console), and has it started. petasus_errors
    adds the seconds, which it reads in the error. Where the call cannot be written down it starts nothing: a model that
    rests until a time is there again then, and any other has failed."""
    from litellm.proxy._types import ProxyException

    rests = told(model, "rests")
    if not isinstance(rests, dict):
        return
    if auth.user_id != REGISTRATION and not rests.get("woken"):
        try:
            await guard().store.want(model)
        except Exception:
            warn("a model that rests is not started")
            until = rests.get("until")
            if not until:
                raise ProxyException(message=f"The service {model} rests, and cannot be started for now.",
                                     type="internal_server_error", param="model", code=503) from None
            error = refusal(f"The service {model} rests until {until}. It cannot be started before then for now.", "service_resting", "ServiceResting")
            error.petasus_wait = max(math.ceil((moment(until) - datetime.now(timezone.utc)).total_seconds()), SHORTEST_START)
            raise error from None
    wait = start_takes(rests)
    error = refusal(f"The service {model} rests. It starts now, and answers in about {wait} seconds.", "service_resting", "ServiceResting")
    error.petasus_wait = wait
    raise error


async def may_call(model, auth):
    from litellm.proxy.auth.fallback_model_access import is_model_authorized_for_token
    from litellm.proxy.proxy_server import llm_router

    return bool(entries(model)) and await is_model_authorized_for_token(model=model, valid_token=auth, llm_router=llm_router)


def replace(data, model, why):
    meta = metadata(data)
    meta.setdefault(ASKED, data.get("model"))
    meta[WHY] = why
    # For the log of calls, which keeps nothing else of the metadata.
    if isinstance(meta.get("spend_logs_metadata"), dict) or meta.get("spend_logs_metadata") is None:
        meta["spend_logs_metadata"] = {**(meta.get("spend_logs_metadata") or {}), ASKED: meta[ASKED], WHY: why}
    data["model"] = model
    # The caller's own choices of another model were made for the first one, and may lead back to it.
    for name in FALLBACKS:
        data.pop(name, None)


async def ended(data, auth):
    """A model that has ended: another answers, or nobody."""
    from litellm.proxy._types import ProxyException

    first = data.get("model")
    model, seen = first, set()
    while True:
        end = end_of(model)
        if end is None or end.get("ended") is not True:
            break
        seen.add(model)
        successor = end.get("replacement")
        if end.get("answer") is True and successor and successor not in seen and await may_call(successor, auth):
            model = successor
            continue
        text = f"The model {first} ended at {end.get('at')}."
        if successor:
            text += f" Call {successor} instead."
        raise ProxyException(message=text, type="model_ended", param="model", code=410)
    if model != first:
        replace(data, model, "ended")


async def spent(auth):
    """What the key has used, in all gateways, without what this call holds of it until it ends."""
    from litellm.proxy.proxy_server import get_current_spend

    spend = await get_current_spend(counter_key=f"spend:key:{auth.token}", fallback_spend=auth.spend or 0.0)
    held = auth.budget_reservation if isinstance(getattr(auth, "budget_reservation", None), dict) else {}
    return spend - float(held.get("reserved_cost") or 0.0)


async def over_limit(data, auth, call_type):
    """A key whose tokens of the month are used up, and that may go on with a smaller model."""
    import litellm

    more = (auth.metadata or {}).get("petasus_overflow")
    if not isinstance(more, dict):
        return
    limit = more.get("from")
    if not isinstance(limit, (int, float)) or isinstance(limit, bool):
        return
    try:
        used = await spent(auth)
    except Exception:
        warn("the use of a key is not known, and the model that was asked for answers")
        return
    if used < limit:
        return

    def refuse(why):
        raise litellm.BudgetExceededError(current_cost=used, max_budget=limit, message=why, entity_type="key", entity_id=auth.key_alias)

    model = more.get("model")
    if call_type not in TEXT:
        refuse("The smaller model of the API key answers only questions in text")
    if any(p.get("type") not in (None, "text", "input_text", "output_text", "message", "thinking", "redacted_thinking", "reasoning",
                                 "tool_use", "tool_result", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output")
           for p in parts(data)):
        refuse("The smaller model of the API key answers only questions in text")
    if model == data.get("model"):
        return
    end = end_of(model)
    if (end is not None and end.get("ended") is True) or not await may_call(model, auth):
        refuse(f"The API key may not call its smaller model {model}")
    replace(data, model, "limit")


def by_length(data):
    """Where LiteLLM chooses between two models by how hard the question is, each takes what is too long for the
    other. LiteLLM itself goes only from an easier level to a harder one, and the small model may be the longer."""
    for e in entries(data.get("model")):
        config = (e.get("litellm_params") or {}).get("complexity_router_config")
        if not isinstance(config, dict):
            continue
        models = sorted({m for m in (config.get("tiers") or {}).values() if isinstance(m, str)})
        data.pop(LONG, None)
        if len(models) == 2:
            metadata(data)[PAIR] = models
            data[LONG] = [{models[0]: [models[1]]}, {models[1]: [models[0]]}]
        return


def stand_ins(data):
    """Where LiteLLM chooses between two models by how hard the question is, it sends the call to the chosen one by that
    one's own name, with that one's own settings. So what the name says of a model that fails goes with the call: which
    others are asked, one after the other, how often each is asked again, and how long a stream may take to begin."""
    for e in entries(data.get("model")):
        standby = (e.get("model_info") or {}).get(STANDBY)
        if not isinstance(standby, dict) or not isinstance(standby.get("models"), dict):
            continue
        # The caller's own would lead elsewhere.
        data["fallbacks"] = [{model: list(others)} for model, others in standby["models"].items()]
        data["num_retries"] = int(standby.get("retries") or 0)
        data.pop("stream_ttft_timeout", None)
        if standby.get("firstTokenSeconds"):
            # With the mark that a caller's own limit has, LiteLLM does not count against the model what this name alone
            # finds too slow: others call the model too.
            data["stream_ttft_timeout"], data["client_side_stream_ttft_timeout"] = float(standby["firstTokenSeconds"]), True
        metadata(data)[STANDBY] = sorted({*standby["models"], *(m for others in standby["models"].values() for m in others)})
        return


def longer(data):
    """The model that has answered in the place of the one that was chosen for the question, as the call was too long
    for that, or None."""
    meta = metadata(data)
    tried = meta.get("previous_models")
    if tried and tried[-1].get("exception_type") != TOO_LONG:
        return None
    chosen = (meta.get("routing_decision") or {}).get("routed_model")
    # The entry that the call was sent to last. An answer of Anthropic's API has it nowhere else.
    details = getattr(data.get("litellm_logging_obj"), "model_call_details", None) or {}
    number = ((details.get("litellm_params") or {}).get("model_info") or {}).get("id")
    if not number or chosen not in meta.get(PAIR, ()):
        return None
    return next((m for m in meta[PAIR] if m != chosen and any((e.get("model_info") or {}).get("id") == number for e in entries(m))), None)


# The replica


def beginning(data):
    """What a conversation has in each of its calls: all up to the first thing that the user says. None for a call
    that is no conversation, or of which that cannot be told, as a plain prompt."""
    said = data.get("messages") or data.get("input")
    if isinstance(said, list):
        first = next((n for n, m in enumerate(said) if isinstance(m, dict) and m.get("role") == "user"), None)
        said = None if first is None else said[: first + 1]
    if not said:
        return None
    return json.dumps([data.get("system"), data.get("instructions"), said], sort_keys=True, default=str)


def keep_together(data, auth, call_type):
    """Names the conversation of a call to a model with several pods, where the caller does not. LiteLLM sends a
    conversation to the same pod until an hour has passed without a call, and all gateways to the same one. A new
    one goes to the pod with the fewest calls, and so does a call without a name. The calls of a key are not kept
    together: an application with one key would never use more than one pod."""
    from litellm.constants import CALLER_SESSION_ID_METADATA_KEY
    from litellm.router_utils.kubernetes_pod_discovery import KubernetesPodDiscovery

    if call_type not in TEXT or not any((e.get("litellm_params") or {}).get("kubernetes_pod_discovery") is True for e in entries(data.get("model"))):
        return
    if KubernetesPodDiscovery._session_id(data) is None:
        start = beginning(data)
        if start is not None:
            # LiteLLM writes the name in its log of calls: nobody may find out from it what was asked.
            secret = (KEY or secrets.token_hex(16)).encode()
            name = hmac.new(secret, f"{auth.token}\0{start}".encode("utf-8", "surrogatepass"), hashlib.sha256)
            metadata(data)[CALLER_SESSION_ID_METADATA_KEY] = "conversation-" + name.hexdigest()[:16]


# What LiteLLM counts


# What a call was told that was refused on purpose: no model failed.
ON_PURPOSE = (" was stopped by its workspace for now", " rests. It starts now, and answers in about ", " rests until ")


def refused_on_purpose(payload):
    """Whether a call of LiteLLM's log is one that not_halted or not_resting refused."""
    meta = payload.get("metadata")
    error = (json.loads(meta) if isinstance(meta, str) else meta or {}).get("error_information") or {}
    return error.get("error_class") == "ProxyException" and any(text in str(error.get("error_message")) for text in ON_PURPOSE)


def count_no_failures_on_purpose():
    """LiteLLM adds up for each day, key and model what was asked and what failed, and not why. The console has its
    usage and its reports from there. LiteLLM has no hook for it, so this goes around the one function that counts."""
    from litellm.proxy.db.db_spend_update_writer import DBSpendUpdateWriter as Writer

    name = "_common_add_spend_log_transaction_to_daily_transaction"
    counted = getattr(Writer, name)

    async def count(self, payload, *args, **kwargs):
        day = await counted(self, payload, *args, **kwargs)
        try:
            if day and day["failed_requests"] and refused_on_purpose(payload):
                day["failed_requests"] = 0
        except Exception:
            warn("a call that was refused on purpose counts as failed")
        return day

    setattr(Writer, name, count)


try:
    count_no_failures_on_purpose()
except Exception:
    warn("calls that are refused on purpose count as failed")


class Hooks(CustomLogger):
    async def async_pre_call_hook(self, user_api_key_dict, cache, data, call_type):
        """Once for each call, before LiteLLM chooses where it goes."""
        cleaned(data)
        for name in ("metadata", "litellm_metadata"):
            for notes in (data.get(name), (data.get(name) or {}).get("spend_logs_metadata") if isinstance(data.get(name), dict) else None):
                if isinstance(notes, dict):
                    notes.pop(ASKED, None)
                    notes.pop(WHY, None)
                    notes.pop(PAIR, None)
                    notes.pop(STANDBY, None)
        for part in parts(data):
            # The name of a picture in vLLM's cache: another workspace's could be asked for by it.
            part.pop("uuid", None)
        if data.get("model"):
            await ended(data, user_api_key_dict)
            # Before the limit, so that no smaller model answers in its place, and after, for the smaller model.
            not_halted(data["model"])
            await over_limit(data, user_api_key_dict, call_type)
            not_halted(data["model"])
            await not_resting(data["model"], user_api_key_dict)
            try:
                noted(data["model"], user_api_key_dict.user_id)
            except Exception:
                warn("a call is not written down")
            try:
                by_length(data)
            except Exception:
                warn("a call that is too long for one model goes to no other")
            try:
                stand_ins(data)
            except Exception:
                warn("no other model answers where the chosen one fails")
            try:
                keep_together(data, user_api_key_dict, call_type)
            except Exception:
                warn("a call goes to any pod of its model")
        return data

    async def async_pre_call_deployment_hook(self, kwargs, call_type):
        """Before each sending: the first, one again, and one to another model."""
        from litellm.proxy._types import ProxyException

        try:
            return salted(kwargs, call_type)
        except Exception as e:
            warn("a call is refused, as it has no salt")
            raise ProxyException(message=f"The gateway cannot keep the cache of the workspaces apart, and does not send the call: {e}.",
                                 type="internal_server_error", param=None, code=500) from None

    async def async_logging_hook(self, kwargs, result, call_type):
        """Before any logger hears of a call that went well."""
        forget(kwargs)
        try:
            # An answer may take longer than the time after which a model without calls rests.
            meta = metadata(kwargs.get("litellm_params") or {})
            noted(meta.get("model_group"), meta.get("user_api_key_user_id"))
        except Exception:
            warn("the end of a call is not written down")
        return kwargs, result

    async def async_log_failure_event(self, kwargs, response_obj, start_time, end_time):
        """The same for one that failed. LiteLLM has no hook before the loggers here, so this one has to be in the
        list of callbacks before them."""
        forget(kwargs)

    async def async_post_call_response_headers_hook(self, data, user_api_key_dict, response, request_headers=None, litellm_call_info=None):
        """Tells the caller which model answered in the place of another, and when a model ends."""
        try:
            headers, meta = {}, metadata(data)
            if meta.get(ASKED):
                headers = {"x-petasus-model": data["model"], "x-petasus-asked-model": meta[ASKED], "x-petasus-replaced": meta[WHY]}
            other = longer(data)
            if other:
                headers = {"x-petasus-model": other, "x-petasus-asked-model": meta.get(ASKED) or data["model"], "x-petasus-replaced": "length"}
            model = meta.get(ASKED) or data.get("model")
            end = end_of(model)
            if end is not None:
                headers["sunset"] = email.utils.format_datetime(datetime.fromisoformat(end["at"].replace("Z", "+00:00")), usegmt=True)
                if end.get("replacement"):
                    headers["x-petasus-successor-model"] = end["replacement"]
            return {k: v for k, v in headers.items() if isinstance(v, str) and v.isascii() and v.isprintable()}
        except Exception:
            warn("an answer goes without its headers")
            return None


handler = Hooks()
