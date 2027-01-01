# What a caller is told of a call that failed. LiteLLM loads it as a callback (litellm_settings.callbacks).
#
# LiteLLM answers a limit of the caller and a model that is busy with the same status 429, and gives an error
# that it finds before it looks at the call, such as a used-up limit, no number. A program then does not know
# whether to wait or to ask for a higher limit, and nobody finds the call in the log. So:
#
#   429, retry-after   a limit by the minute, of the key or its team. LiteLLM's own, unchanged.
#   503, retry-after   the model takes no calls for now: its server is busy, restarts or is not there, or
#                      LiteLLM pauses it after failures.
#   503, error.code    service_halted: the workspace has stopped the calls of the model or the group for now
#                      (petasus_hooks). It is open again when somebody opens it, so the caller waits a minute.
#                      service_resting: the model gave its GPUs back, as its workspace lets it while nobody calls it or
#                      at set times. This call starts it, and retry-after is the time that its last start took.
#   422, error.limit   a limit of the month is used up: key, member (the person in the workspace), or workspace. So is
#                      a call that is too long for the smaller model that answers after a key's limit.
#   400                the call is too long for each model that may answer it. LiteLLM's words are left out, as they
#                      name its settings, and a length that is not the model's (max_input_tokens). Those of the
#                      model's server stay, which have the lengths.
#   all                error.litellm_call_id and the header x-litellm-call-id: the number in the log of calls.
#                      In an answer that has begun, the error's own frame has the number.
#
# It never decides whether a call goes through. LiteLLM has refused the call, or failed, before it hears of it,
# and it changes only answers that are errors, and no error into anything else. Where it fails itself, LiteLLM's
# answer goes out as it was. It keeps nothing between calls, so any number of gateways may run.
import contextvars
import json
import math
import re

from litellm.integrations.custom_logger import CustomLogger

NUMBER = "x-litellm-call-id"
# When to try again, in seconds, where nobody says it: a limit by the minute, and a model.
MINUTE, SOON = 60, 10
# A server may ask for any time. No program should sleep longer than this.
LONGEST = 600
# An error is short. What is longer goes out unread.
LARGEST = 256 << 10
LIMITS = {
    "key": ("key", "the API key"),
    "team_member": ("member", "the person in charge of the API key"),
    "team": ("workspace", "the workspace"),
}
# The names of the errors of a connection that was not made, in the HTTP clients that LiteLLM uses.
NOT_CONNECTED = {"ConnectError", "ConnectTimeout", "ClientConnectorError", "ClientConnectorDNSError", "ConnectionRefusedError"}


def warn(what):
    try:
        from litellm._logging import verbose_proxy_logger

        verbose_proxy_logger.warning("petasus_errors: %s", what, exc_info=True)
    except Exception:
        pass


def causes(error):
    """The error and those behind it."""
    seen = []
    todo = [error]
    while todo and len(seen) < 20:
        e = todo.pop()
        if isinstance(e, BaseException) and not any(e is s for s in seen):
            seen.append(e)
            todo += [getattr(e, "original_exception", None), e.__cause__, e.__context__]
    return seen


def asked_to_wait(errors):
    """The seconds that the model's server or LiteLLM's pause asks for."""
    for e in errors:
        pause = getattr(e, "cooldown_time", None)
        found = [pause] if isinstance(pause, (int, float)) else []
        for headers in (getattr(e, "litellm_response_headers", None), getattr(getattr(e, "response", None), "headers", None)):
            if headers is not None:
                found += [headers.get("retry-after"), headers.get("llm_provider-retry-after")]
        for value in found:
            try:
                seconds = math.ceil(float(value))
            except (TypeError, ValueError, OverflowError):
                continue  # none, or a date
            if seconds > 0:
                return min(seconds, LONGEST)
    return SOON


def server_says(error):
    """The words of a model's server in LiteLLM's of a call that is too long, or nothing."""
    found = re.search(r'(?:Exception - |")([^\n"{}]*maximum context length[^\n"{}]*)', str(error))
    return found.group(1).strip()[:500] if found else ""


def verdict(error, replaced=None):
    """What to change in the answer: status, code, wait, text and limit, each only where it is to change, and words in the
    place of LiteLLM's. replaced is why
    petasus_hooks let another model answer than the one that was asked for."""
    import litellm
    from fastapi import HTTPException
    from litellm.proxy._types import ProxyException
    from litellm.types.router import RouterRateLimitError, RouterRateLimitErrorBasic

    if isinstance(error, litellm.BudgetExceededError):
        name, words = LIMITS.get(str(error.entity_type), (None, "the API key or of what it belongs to"))
        return {"limit": name, "text": f"The usage limit of {words} is used up. Raise the limit, or wait until it starts again."}
    if replaced == "limit" and isinstance(error, litellm.ContextWindowExceededError):
        # The model that was asked for may have taken it.
        text = "The usage limit of the API key is used up, and the request is too long for the smaller model that answers since."
        return {"status": 422, "limit": "key", "text": text, "words": server_says(error)}
    if isinstance(error, litellm.ContextWindowExceededError):
        return {"text": "The request is too long for the model. Shorten it, or ask for a shorter answer.", "words": server_says(error)}
    if isinstance(error, ProxyException) and error.type in ("service_halted", "service_resting"):
        return {"code": error.type, "wait": min(getattr(error, "petasus_wait", MINUTE), LONGEST)}
    if isinstance(error, (HTTPException, ProxyException)):
        # LiteLLM's own answer, of its limits by the minute too.
        return {}
    errors = causes(error)
    if isinstance(
        error, (litellm.RateLimitError, litellm.ServiceUnavailableError, RouterRateLimitError, RouterRateLimitErrorBasic)
    ) or any(type(e).__name__ in NOT_CONNECTED for e in errors):
        wait = asked_to_wait(errors)
        text = f"The model takes no requests for now, as it is busy or restarts. Try again in {wait} seconds."
        return {"status": 503, "wait": wait, "text": text}
    return {}


def changed(body, note, status):
    """The JSON of an error with the number and the verdict in it."""
    error = body.get("error")
    if not isinstance(error, dict):
        # FastAPI's {"detail": ...}, or the frame of an error in the Responses API.
        error = body
    if note.get("text") and isinstance(error.get("message"), str):
        # LiteLLM's words stay: they say what the model's server answered.
        words = note.get("words", error["message"])
        error["message"] = f"{note['text']} ({words})" if words else note["text"]
    if note.get("limit"):
        error["limit"] = note["limit"]
    if note.get("status"):
        if "code" in error:
            error["code"] = type(error["code"])(status) if isinstance(error["code"], (int, str)) else str(status)
            if error is not body:
                error["type"] = "service_unavailable_error" if status == 503 else "invalid_request_error"
        elif body.get("type") == "error":
            error["type"] = "overloaded_error" if status == 503 else "invalid_request_error"  # Anthropic's API
    if note.get("code"):
        error["code"] = note["code"]
    if note.get("number"):
        error["litellm_call_id"] = note["number"]
    return body


class Answers:
    """The middleware that changes the answers. The callback leaves it a note of the call that failed."""

    def __init__(self, app, notes):
        self.app, self.notes = app, notes

    async def __call__(self, scope, receive, send):
        if scope["type"] != "http":
            return await self.app(scope, receive, send)
        note = {}
        self.notes.set(note)
        held = []  # the messages of an error, until it is complete
        state = {"size": 0, "stream": False}

        async def out(message):
            if message["type"] == "http.response.start":
                if message["status"] >= 400 and note:
                    held.append(message)
                    return
                state["stream"] = message["status"] < 400
            elif held:
                held.append(message)
                state["size"] += len(message.get("body", b""))
                if message.get("more_body") and state["size"] <= LARGEST:
                    return
                messages = held[:]
                held.clear()
                if not message.get("more_body"):
                    messages = self.error(messages, note)
                for m in messages:
                    await send(m)
                return
            elif state["stream"] and note and message.get("body"):
                message = self.frame(message, note)
            await send(message)

        try:
            await self.app(scope, receive, out)
        finally:
            for m in held:
                await send(m)

    def error(self, messages, note):
        try:
            start = messages[0]
            headers = {k.lower(): v for k, v in start["headers"]}
            if b"content-encoding" in headers:
                return messages
            status = note.get("status") or start["status"]
            wait = note.get("wait") or {429: MINUTE, 503: SOON}.get(status)
            mine = {}
            if wait and (note.get("wait") or b"retry-after" not in headers):
                mine[b"retry-after"] = str(wait).encode()
            if note.get("number"):
                mine[NUMBER.encode()] = note["number"].encode()
            data = b"".join(m.get("body", b"") for m in messages[1:])
            if b"json" in headers.get(b"content-type", b""):
                body = json.loads(data)
                if isinstance(body, dict):
                    data = json.dumps(changed(body, note, status), ensure_ascii=False).encode()
                    mine[b"content-length"] = str(len(data)).encode()
            kept = [(k, v) for k, v in start["headers"] if k.lower() not in mine]
            return [{**start, "status": status, "headers": kept + list(mine.items())}, {"type": "http.response.body", "body": data}]
        except Exception:
            warn("an error goes out as LiteLLM wrote it")
            return messages

    def frame(self, message, note):
        """An answer that has begun ends with a frame of the error."""
        try:
            lines = message["body"].split(b"\n")
            for i, line in enumerate(lines):
                if not line.startswith(b"data: {"):
                    continue
                body = json.loads(line[6:])
                if body.get("type") == "response.failed":
                    body["response"]["error"]["litellm_call_id"] = note["number"]
                    lines[i] = b"data: " + json.dumps(body, ensure_ascii=False).encode()
                elif isinstance(body.get("error"), dict) or body.get("type") == "error":
                    lines[i] = b"data: " + json.dumps(changed(body, note, note.get("status")), ensure_ascii=False).encode()
            return {**message, "body": b"\n".join(lines)}
        except Exception:
            warn("the end of an answer goes out as LiteLLM wrote it")
            return message


def install():
    """Puts the middleware around LiteLLM once, and returns where it looks for notes. LiteLLM reads its
    configuration, and this file, when its application has started, and may read it again."""
    from litellm.proxy.proxy_server import app

    notes = getattr(app.state, "petasus_errors", None)
    if notes is None:
        notes = contextvars.ContextVar("petasus_errors")
        if app.middleware_stack is None:
            app.add_middleware(Answers, notes=notes)
        else:
            app.middleware_stack = Answers(app.middleware_stack, notes)
        app.state.petasus_errors = notes
    return notes


class Errors(CustomLogger):
    def __init__(self):
        super().__init__()
        self.notes = None
        try:
            self.notes = install()
        except Exception:
            warn("not installed: errors go out as LiteLLM writes them")

    async def async_post_call_failure_hook(self, request_data, original_exception, user_api_key_dict, traceback_str=None):
        """LiteLLM calls it once for a call that failed, wherever it did, and writes the answer after it."""
        try:
            note = self.notes.get(None) if self.notes else None
            if note is None:
                return
            number = request_data.get("litellm_call_id")
            # As LiteLLM takes a number of the caller's too.
            if isinstance(number, str) and 0 < len(number) <= 200 and number.isascii() and number.isprintable():
                note["number"] = number
            whys = [request_data[m].get("petasus_replaced") for m in ("litellm_metadata", "metadata") if isinstance(request_data.get(m), dict)]
            note.update(verdict(original_exception, next(filter(None, whys), None)))
        except Exception:
            warn("an error is not looked at")


handler = Errors()
