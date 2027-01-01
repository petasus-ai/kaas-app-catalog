"""Tests in the image that nothing goes past the guardrails (charts/litellm/files/petasus_guard.py):

    docker run --rm -i --network none -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/guard.py

The gateway runs here with the plugin and a model's server on this machine, which streams its answers in pieces of
three characters. There is no database: the first gateway cannot read its policies, and refuses all calls. The second
gets them from the test. Last, each path of LiteLLM is one that is checked, that is refused, or that calls no model, so
that a path of a new version is seen here. guard_scan.py tests what is found and how it is masked.
"""
import http.client
import json
import os
import re
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
NUMBER, PLAIN, CARD, LABEL = "800101-1234560", "8001011234560", "4111 1111 1111 1111", "[number]"
TEXT, TOOL = f"The number {NUMBER} is mine.", json.dumps({"to": f"n {NUMBER}", "id": int(PLAIN)})
MASKED, MASKED_TOOL = f"The number {LABEL} is mine.", {"to": f"n {LABEL}", "id": LABEL}
USAGE = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
sent, wrong = [], []
MAIL, MAIL_LABEL = "kim@example.com", "[mail]"
POLICIES = {"revision": "1", "labels": {"ResidentNumber": LABEL, "Email": MAIL_LABEL}, "policies": [
    {"name": "Masking", "hosts": ["relay.platform"], "providers": ["acme"], "rules": [{"kind": "Email", "action": "Mask", "on": ["Question"]}]},
    {"name": "common", "common": True, "rules": [
    {"kind": "ResidentNumber", "action": "Mask", "on": ["Question", "Answer", "ToolCall"]}, {"kind": "CardNumber", "action": "Block", "on": ["Question", "Answer"]}]}]}
PRELOAD = f"""
from litellm.integrations.custom_logger import CustomLogger
from litellm.proxy.proxy_server import app
guard = app.state.petasus_guard
guard.bundle, guard.known = guard.save.__globals__["Bundle"]({POLICIES!r}), True
handler = CustomLogger()
"""
# Writes down all that LiteLLM gives to a logger that is after the guard, such as Langfuse.
LOGGER = """
from litellm.integrations.custom_logger import CustomLogger
class Logger(CustomLogger):
    async def async_log_success_event(self, kwargs, response_obj, start_time, end_time):
        with open("/tmp/logged", "a") as f:
            f.write(ascii(kwargs) + ascii(response_obj) + chr(10))
    async_log_failure_event = async_log_success_event
handler = Logger()
"""
# Paths of LiteLLM that the guard lets through unread. They manage LiteLLM, tell of it, or are the platform's own.
MANAGE = re.compile(
    r"/(?:|_next|access_group|active|add|alerts?|alerting|artifact|audit|auto_router|budget|cache|callbacks?|claude-code|compliance|config|coordination_redis|cost|credentials"
    r"|customer|debug|delete|docs|email|end_user|fallbacks?|favicon|get|get_|global|guardrails|health|in_product_nudges|invitation|jwt|key|lazy|lens|litellm|login|management"
    r"|metrics|model|model_access_group|model_group|model_hub|moyai|oauth2?|onboarding|openapi|organization|petasus|policies|policy|project|prompts|provider|public|queue_info|redoc|reload"
    r"|robots|routes|scalar|schedule|scim|session|settings|spend|sso|subscription_accounts|swagger|tag|team|telemetry|test|ui|update|upload|usage|user|user_agent|vertex_ai_settings"
    r"|\.well-known|v1/(?:access_group|agents_public|memory|metrics|rust_control_plane|tool|unified)|v2/(?:guardrails|key|login|model|organization|team|user)|v3/login)(?:[/._\-].*|$)"
)


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
        sent.append(asked)
        text = f"This is {CARD} and more" if asked["model"].endswith("card") else TEXT
        if "response_format" in asked:
            # The question of how hard a question is.
            text = json.dumps({"tier": "SIMPLE"})
        whole, events = getattr(self, "say_" + self.path.rsplit("/", 1)[1])(text)
        body = json.dumps(whole).encode()
        if asked.get("stream"):
            body = b"".join((f"event: {e['type']}\n" if "type" in e else "").encode() + b"data: " + json.dumps(e).encode() + b"\n\n" for e in events)
            body += b"" if "type" in events[0] else b"data: [DONE]\n\n"
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream" if asked.get("stream") else "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def say_completions(self, text):
        base = {"id": "a", "created": 1, "model": "m"}
        if "/chat/" not in self.path:
            base["object"] = "text_completion"
            return ({**base, "usage": USAGE, "choices": [{"index": 0, "text": text, "finish_reason": "stop"}]},
                    [{**base, "choices": [{"index": 0, "text": p, "finish_reason": None}]} for p in pieces(text)] + [{**base, "choices": [{"index": 0, "text": "", "finish_reason": "stop"}]}])
        call = {"id": "c", "type": "function", "function": {"name": "send", "arguments": TOOL}}
        deltas = [{"role": "assistant", "content": ""}] + [{"reasoning_content": p} for p in pieces(text)] + [{"content": p} for p in pieces(text)]
        deltas += [{"tool_calls": [{**call, "index": 0, "function": {"name": "send", "arguments": ""}}]}] + [{"tool_calls": [{"index": 0, "function": {"arguments": p}}]} for p in pieces(TOOL)]
        chunk = {**base, "object": "chat.completion.chunk"}
        return ({**base, "object": "chat.completion", "usage": USAGE, "choices": [{"index": 0, "finish_reason": "tool_calls", "message": {"role": "assistant", "content": text, "reasoning_content": text, "tool_calls": [call]}}]},
                [{**chunk, "choices": [{"index": 0, "delta": d, "finish_reason": None}]} for d in deltas] + [{**chunk, "choices": [{"index": 0, "delta": {}, "finish_reason": "tool_calls"}]}])

    def say_responses(self, text):
        part = {"type": "output_text", "text": text, "annotations": []}
        items = [{"type": "message", "id": "m", "role": "assistant", "status": "completed", "content": [part]},
                 {"type": "function_call", "id": "f", "call_id": "c", "name": "send", "arguments": TOOL, "status": "completed"}]
        whole = {"id": "resp_a", "object": "response", "created_at": 1, "status": "completed", "model": "m", "output": items, "tools": [], "parallel_tool_calls": True, "tool_choice": "auto",
                 "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
        at = {"item_id": "m", "output_index": 0, "content_index": 0}
        events = [{"type": "response.created", "response": {**whole, "output": []}}, {"type": "response.output_item.added", "output_index": 0, "item": {**items[0], "content": []}}]
        events += [{"type": "response.output_text.delta", **at, "delta": p} for p in pieces(text)]
        events += [{"type": "response.output_text.done", **at, "text": text}, {"type": "response.content_part.done", **at, "part": part}, {"type": "response.output_item.done", "output_index": 0, "item": items[0]}]
        events += [{"type": "response.function_call_arguments.delta", "item_id": "f", "output_index": 1, "delta": p} for p in pieces(TOOL)]
        events += [{"type": "response.function_call_arguments.done", "item_id": "f", "output_index": 1, "arguments": TOOL}, {"type": "response.completed", "response": whole}]
        return whole, [{**e, "sequence_number": i} for i, e in enumerate(events)]

    def say_messages(self, text):
        blocks = [{"type": "text", "text": text}, {"type": "tool_use", "id": "t", "name": "send", "input": json.loads(TOOL)}]
        whole = {"id": "msg_a", "type": "message", "role": "assistant", "model": "m", "content": blocks, "stop_reason": "tool_use", "usage": {"input_tokens": 1, "output_tokens": 1}}
        events = [{"type": "message_start", "message": {**whole, "content": []}}]
        for i, (start, deltas) in enumerate((({"type": "text", "text": ""}, [{"type": "text_delta", "text": p} for p in pieces(text)]), ({**blocks[1], "input": {}}, [{"type": "input_json_delta", "partial_json": p} for p in pieces(TOOL)]))):
            events += [{"type": "content_block_start", "index": i, "content_block": start}] + [{"type": "content_block_delta", "index": i, "delta": d} for d in deltas] + [{"type": "content_block_stop", "index": i}]
        return whole, events + [{"type": "message_delta", "delta": {"stop_reason": "tool_use"}, "usage": {"output_tokens": 1}}, {"type": "message_stop"}]

    def say_embeddings(self, text):
        return {"object": "list", "model": "m", "data": [{"object": "embedding", "index": 0, "embedding": [0.1]}], "usage": USAGE}, []


def pieces(text):
    return [text[i : i + 3] for i in range(0, len(text), 3)]


def check(name, got, want=True):
    if got != want:
        wrong.append(f"{name}: {str(got)[:1500]}, not {want}")


def ask(path, body):
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=60)
    sent.clear()
    try:
        connection.request("POST", path, json.dumps(body), {"Authorization": "Bearer sk-guard", "Content-Type": "application/json"})
        answer = connection.getresponse()
        return answer.status, answer.read().decode()
    finally:
        connection.close()


def gateway(name, callbacks, test):
    folder = "/tmp/" + name
    os.makedirs(folder)
    for file in ("petasus_guard.py", "petasus_guard_scan.py", "petasus_hooks.py"):
        with open("/plugin/" + file) as f, open(f"{folder}/{file}", "w") as g:
            g.write(f.read())
    with open(folder + "/preload.py", "w") as f:
        f.write(PRELOAD)
    with open(folder + "/logger.py", "w") as f:
        f.write(LOGGER)
    base = f"http://127.0.0.1:{model.server_port}"
    models = [{"model_name": n + suffix, "litellm_params": {"model": f"{p}/{n}{suffix}", "api_key": "sk-model", "api_base": base + v, "num_retries": 0}}
              for n, p, v in (("a", "hosted_vllm", "/v1"), ("openai", "openai", "/v1"), ("anthropic", "anthropic", "")) for suffix in ("", "-card")]
    # The models outside, as the platform names them.
    models += [{"model_name": p, "litellm_params": {"model": f"openai/external/{p}/mini", "api_key": "sk-model", "api_base": base + "/v1", "num_retries": 0}} for p in ("acme", "other")]
    # Names that choose by how hard the question is, without a model outside and with one that stands in for both.
    for route, more in (("choice", []), ("choice-outside", ["acme"])):
        config = {"tiers": {"SIMPLE": "a", "MEDIUM": "a", "COMPLEX": "openai", "REASONING": "openai"}, "classifier_type": "llm", "classifier_llm_config": {"model": "a", "timeout_ms": 5000},
                  "classifier_fallback": "default_model", "max_tokens_from_tier_model": False, "context_compaction": False}
        models.append({"model_name": route, "litellm_params": {"model": "auto_router/complexity_router", "complexity_router_default_model": "openai", "complexity_router_config": config},
                       "model_info": {"petasus_standby": {"models": {"a": ["openai", *more], "openai": ["a", *more]}, "retries": 0}}})
    with open(folder + "/config.yaml", "w") as f:
        json.dump({"model_list": models, "litellm_settings": {"callbacks": callbacks}, "general_settings": {"master_key": "sk-guard"}}, f)
    log = open(folder + "/log", "w+")
    there = {"PETASUS_GUARD_DATABASE": "guardrails", "DATABASE_HOST": "127.0.0.1", "DATABASE_PORT": "1", "DATABASE_USER": "u", "DATABASE_PASSWORD": "p", "PETASUS_CACHE_SALT_KEY": "k" * 32}
    run = subprocess.Popen(["litellm", "--port", "4000", "--config", folder + "/config.yaml"], stdout=log, stderr=log, env={**os.environ, **there})
    try:
        for _ in range(120):
            try:
                if ask_health() == 200:
                    break
            except OSError:
                time.sleep(1)
            if run.poll() is not None:
                break
        if run.poll() is not None:
            log.seek(0)
            sys.exit("the gateway did not start:\n" + log.read()[-3000:])
        test()
        log.flush()
        log.seek(0)
        check(f"{name}: a number is in the log", NUMBER in log.read(), False)
    finally:
        run.terminate()
        run.wait()


def ask_health():
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=5)
    try:
        connection.request("GET", "/health/liveliness")
        return connection.getresponse().status
    finally:
        connection.close()


def put_together(answer):
    """The text and the tool's arguments of a stream, as a client reads them."""
    text = tool = ""
    for line in answer.splitlines():
        if not line.startswith("data: {"):
            continue
        e = json.loads(line[6:])
        delta = e.get("delta")
        if e.get("type") == "response.output_text.delta":
            text += delta
        elif e.get("type") == "response.function_call_arguments.delta":
            tool += delta
        elif isinstance(delta, dict):
            text, tool = text + (delta.get("text") or ""), tool + (delta.get("partial_json") or "")
        for c in e.get("choices") or []:
            text += c.get("text") or (c.get("delta") or {}).get("content") or ""
            tool += "".join(t["function"].get("arguments") or "" for t in (c.get("delta") or {}).get("tool_calls") or [])
    return text, tool


TURN = [{"role": "user", "content": TEXT}]
APIS = {
    "/v1/chat/completions": {"messages": TURN + [{"role": "assistant", "content": None, "tool_calls": [{"id": "c", "type": "function", "function": {"name": "send", "arguments": TOOL}}]}, {"role": "tool", "tool_call_id": "c", "content": TEXT}]},
    "/v1/completions": {"prompt": TEXT},
    "/v1/responses": {"instructions": TEXT, "input": [{"role": "user", "content": [{"type": "input_text", "text": TEXT[:14]}, {"type": "input_text", "text": TEXT[14:]}]}]},
    "/v1/messages": {"system": TEXT, "messages": TURN, "max_tokens": 5},
}


def unread():
    for path, body in APIS.items():
        status, answer = ask(path, {**body, "model": "a"})
        check(f"{path} before the policies are known", (status, len(sent), "guardrail_unavailable" in answer), (503, 0, True))


def whole():
    for path, body in APIS.items():
        for name in ("a", "openai", "anthropic"):
            if name == "anthropic" and path != "/v1/messages":
                continue
            for stream in (False, True):
                what = f"{path}, {name}{', a stream' if stream else ''}"
                status, answer = ask(path, {**body, "model": name, "stream": stream})
                check(f"{what}: the question", (status, len(sent), NUMBER in json.dumps(sent), PLAIN in json.dumps(sent), LABEL in json.dumps(sent)), (200, 1, False, False, True))
                check(f"{what}: the answer has the number", NUMBER in answer or PLAIN in answer, False)
                if stream:
                    text, tool = put_together(answer)
                    check(f"{what}: the text", text, MASKED)
                    check(f"{what}: the tool", json.loads(tool or "null"), None if path == "/v1/completions" else MASKED_TOOL)
                else:
                    check(f"{what}: the answer is masked", MASKED in answer, True)
                status, answer = ask(path, {**body, "model": name + "-card", "stream": stream})
                check(f"{what}: a blocked answer", (status, "content_blocked" in answer, "4111" in answer, "and more" in answer), (200 if stream else 400, True, False, False))
    status, answer = ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": CARD}]})
    check("a blocked question", (status, len(sent), "content_blocked" in answer, "4111" in answer), (400, 0, True, False))
    for name, goes in (("acme", MAIL_LABEL), ("other", MAIL), ("a", MAIL)):
        status, _ = ask("/v1/chat/completions", {"model": name, "messages": [{"role": "user", "content": f"Write to {MAIL} now."}]})
        check(f"a mail address to {name}", (status, sent[-1]["messages"][0]["content"]), (200, f"Write to {goes} now."))
    status, _ = ask("/v1/embeddings", {"model": "a", "input": [TEXT]})
    check("embeddings", (status, sent[-1]["input"]), (200, [MASKED]))
    status, _ = ask("/v1/completions", {"model": "a", "prompt": [1, 2]})
    check("token IDs", (status, len(sent)), (400, 0))
    for path in ("/v1/files", "/v1/batches", "/queue/chat/completions", "/v1beta/models/a:generateContent", "/models/a:generateContent", "/v1/realtime/client_secrets", "/v1/evals"):
        status, answer = ask(path, {"model": "a", "messages": TURN, "contents": [{"parts": [{"text": TEXT}]}]})
        check(f"{path} is refused", (status, len(sent)), (403, 0))
    time.sleep(3)
    with open("/tmp/logged") as f:
        logged = f.read()
    check("a logger", (logged.count("\n") > 20, NUMBER in logged, PLAIN in logged, CARD in logged), (True, False, False, False))


def choice():
    # What may go outside when both fail is masked as for there, whoever answers, and for the judge too.
    for name, goes in (("choice", MAIL), ("choice-outside", MAIL_LABEL)):
        for path in ("/v1/chat/completions", "/v1/messages"):
            status, answer = ask(path, {"model": name, "max_tokens": 5, "messages": [{"role": "user", "content": f"Write to {MAIL} now."}]})
            check(f"{path}: a mail address to {name}", (status, f"Write to {goes} now." in json.dumps(sent[-1]), MAIL in json.dumps(sent)), (200, True, goes == MAIL))


def paths():
    sys.path.insert(0, "/plugin")
    import petasus_guard as guard
    from litellm.proxy.proxy_server import app

    for route in app.routes:
        path = re.sub(r"\{[^}]*\}", "x", getattr(route, "path", "/"))
        if guard.kind_of(path) is None and not guard.LISTS.fullmatch(path) and not MANAGE.match(path) and (getattr(route, "methods", None) or {"POST"}) - {"GET", "HEAD", "OPTIONS"}:
            wrong.append(f"{path} of LiteLLM is new: does it call a model? Then petasus_guard.py has to know it")


model = ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=model.serve_forever, daemon=True).start()
gateway("unread", ["petasus_guard.handler"], unread)
gateway("whole", ["petasus_guard.handler", "preload.handler", "logger.handler"], whole)
gateway("choice", ["petasus_hooks.handler", "petasus_guard.handler", "preload.handler"], choice)
paths()
print("\n".join(wrong) or "guard: nothing goes past the policies")
sys.stdout.flush()
os._exit(1 if wrong else 0)
