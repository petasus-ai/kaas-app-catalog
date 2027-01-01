"""Tests in the image what a caller is told of a call that failed (charts/litellm/files/petasus_errors.py):

    docker run --rm -i --network none -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/errors.py

The gateway runs here with the plugin, and a model whose server is on this machine too and is busy, gone, or
breaks off. Then the limits, which need a database in a gateway: LiteLLM's own errors go through the plugin and
LiteLLM's own handler. Last, the plugin is broken on purpose, and LiteLLM's answers have to come as they are.
"""
import asyncio
import http.client
import json
import os
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
NUMBER = "x-litellm-call-id"


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
        model = asked["model"]
        if model == "short" and len(json.dumps(asked)) > 5000:
            body = json.dumps({"error": {"message": "This model's maximum context length is 1000 tokens. Shorten it.", "code": 400}}).encode()
            self.send_response(400)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return
        if model in ("429", "503", "500", "400"):
            body = json.dumps({"error": {"message": "said the server", "code": int(model)}}).encode()
            self.send_response(int(model))
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            if model == "503":
                self.send_header("Retry-After", "7")
            self.end_headers()
            self.wfile.write(body)
            return
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Connection", "close")
        self.end_headers()
        chunk = {"id": "a", "object": "chat.completion.chunk", "created": 1, "model": model,
                 "choices": [{"index": 0, "delta": {"role": "assistant", "content": "pong"}, "finish_reason": None}]}
        for data in (chunk, chunk, {"error": {"message": "said the server", "code": 503}}):
            self.wfile.write(b"data: " + json.dumps(data).encode() + b"\n\n")
            self.wfile.flush()
        self.close_connection = True


wrong = []


def check(name, got, want):
    if got != want:
        wrong.append(f"{name}: {got}, not {want}")


def gateway(plugin, test):
    folder = "/tmp/" + plugin
    os.makedirs(folder, exist_ok=True)
    with open("/plugin/petasus_errors.py") as f:
        text = f.read()
    if plugin != "whole":
        old = {"callback": "def verdict(error, replaced=None):", "middleware": "def changed(body, note, status):", "install": "def install():"}[plugin]
        assert text.count(old) == 1, old
        text = text.replace(old, old + "\n    raise ValueError('broken')\n")
    with open(folder + "/petasus_errors.py", "w") as f:
        f.write(text)
    models = [
        {"model_name": m, "litellm_params": {"model": "hosted_vllm/" + m, "api_key": "sk-model", "num_retries": 0,
                                              "api_base": f"http://127.0.0.1:{1 if m == 'gone' else model.server_port}/v1"}}
        for m in ("429", "503", "500", "400", "gone", "breaks", "short")
    ]
    models[-1]["model_info"] = {"max_input_tokens": 2000}
    with open(folder + "/config.yaml", "w") as f:
        json.dump({"model_list": models, "litellm_settings": {"callbacks": ["petasus_errors.handler"]},
                   "router_settings": {"enable_pre_call_checks": True}, "general_settings": {"master_key": "sk-errors", "include_call_id_in_error_body": True}}, f)
    log = open(folder + "/log", "w+")
    run = subprocess.Popen(["litellm", "--port", "4000", "--config", folder + "/config.yaml"], stdout=log, stderr=log)
    try:
        for _ in range(120):
            try:
                if ask("GET", "/health/liveliness")[0] == 200:
                    break
            except OSError:
                time.sleep(1)
            if run.poll() is not None:
                break
        else:
            run.kill()
        if run.poll() is not None:
            log.seek(0)
            sys.exit("the gateway did not start:\n" + log.read()[-3000:])
        test()
    finally:
        run.terminate()
        run.wait()


def ask(method, path, body=None, key="sk-errors"):
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=60)
    try:
        connection.request(method, path, None if body is None else json.dumps(body),
                           {"Authorization": "Bearer " + key, "Content-Type": "application/json"})
        answer = connection.getresponse()
        return answer.status, {k.lower(): v for k, v in answer.getheaders()}, answer.read().decode()
    finally:
        connection.close()


def whole():
    chat = [{"role": "user", "content": "ping"}]
    apis = {"/v1/chat/completions": {"messages": chat}, "/v1/messages": {"messages": chat, "max_tokens": 5},
            "/v1/responses": {"input": "ping"}, "/v1/embeddings": {"input": "ping"}}
    for name, status, wait in (("429", 503, "10"), ("503", 503, "7"), ("gone", 503, "10"), ("500", 500, None), ("400", 400, None)):
        for path, body in apis.items():
            for stream in (False, True) if path != "/v1/embeddings" else (False,):
                got, headers, text = ask("POST", path, {**body, "model": name, "stream": stream})
                error = json.loads(text).get("error", {})
                what = f"{path}, {name}, stream {stream}"
                # A model that failed a moment ago is paused, for 5 seconds at most.
                if status == 503 or "cooldown" not in text:
                    check(what, got, status)
                    if "cooldown" not in text:
                        check(what + ", retry-after", headers.get("retry-after"), wait)
                    else:
                        check(what + ", paused", 1 <= int(headers.get("retry-after", 0)) <= 5, True)
                check(what + ", number", error.get("litellm_call_id"), headers.get(NUMBER) or "one")
                if "code" in error:
                    check(what + ", code", error["code"], str(got))
    for path, body in list(apis.items())[:3]:
        got, headers, text = ask("POST", path, {**body, "model": "breaks", "stream": True})
        check(f"{path}, breaks off", got, 200)
        check(f"{path}, breaks off, number", text.count(headers[NUMBER]), 1)
    # Too long, as the model's server says, or LiteLLM before it asks it.
    for path, body in {"/v1/chat/completions": lambda text: {"messages": [{"role": "user", "content": text}]}, "/v1/responses": lambda text: {"input": text},
                       "/v1/messages": lambda text: {"messages": [{"role": "user", "content": text}], "max_tokens": 5}}.items():
        for words, more in ((1500, " (This model's maximum context length is 1000 tokens. Shorten it.)"), (9000, "")):
            for stream in (False, True):
                got, headers, text = ask("POST", path, {**body(" word" * words), "model": "short", "stream": stream})
                error = json.loads(text)["error"]
                check(f"{path}, too long, {words}, stream {stream}", (got, error["message"], error["type"], error.get("litellm_call_id")),
                      (400, "The request is too long for the model. Shorten it, or ask for a shorter answer." + more, "invalid_request_error", headers.get(NUMBER) or "one"))
    got, headers, text = ask("POST", "/v1/chat/completions", {"messages": chat, "model": "429"}, key="sk-other")
    check("an unknown key", (got >= 400, json.loads(text)["error"].get("litellm_call_id")), (True, headers.get(NUMBER) or "one"))


def broken(status, wait):
    def test():
        got, headers, text = ask("POST", "/v1/chat/completions", {"messages": [{"role": "user", "content": "ping"}], "model": "429"})
        check("a broken plugin", (got, headers.get("retry-after"), json.loads(text)["error"]["message"][:23]), (status, wait, "litellm.RateLimitError:"))

    return test


async def limits():
    import litellm
    from fastapi import Request
    from litellm.proxy import proxy_server
    from litellm.proxy.auth.auth_exception_handler import _as_proxy_exception
    from litellm.proxy.common_request_processing import proxy_exception_from_http_exception
    from litellm.proxy.common_utils.proxy_rate_limit_error import ProxyRateLimitError

    sys.path.insert(0, "/plugin")
    import petasus_errors

    async def told(error, answer, metadata=None):
        async def app(scope, receive, send):
            await petasus_errors.handler.async_post_call_failure_hook({"litellm_call_id": "number-1", "metadata": metadata}, error, None)
            response = await proxy_server.openai_exception_handler(Request(scope), answer(error))
            await response(scope, receive, send)

        sent = []

        async def send(message):
            sent.append(message)

        # The gateway's own stack is not run here: its middleware is, around this application.
        await petasus_errors.Answers(app, petasus_errors.handler.notes)({"type": "http", "path": "/v1/chat/completions", "headers": []}, None, send)
        return sent[0]["status"], {k.decode(): v.decode() for k, v in sent[0]["headers"]}, json.loads(sent[1]["body"])["error"]

    for kind, limit in {"key": "key", "team_member": "member", "team": "workspace", "tag": None}.items():
        error = litellm.BudgetExceededError(3, 2, "Budget has been exceeded! Of=x", entity_type=kind, entity_id="x")
        status, headers, body = await told(error, _as_proxy_exception)
        check(f"the limit of a {kind}", (status, headers.get(NUMBER), body["litellm_call_id"], body.get("limit"), body["type"], headers.get("retry-after")),
              (422, "number-1", "number-1", limit, "budget_exceeded", None))
        check(f"LiteLLM's words for a {kind}", "Budget has been exceeded! Of=x" in body["message"], True)
    long = litellm.ContextWindowExceededError("Hosted_vllmException - the maximum context length, said the server\nmodel=small", "small", "hosted_vllm")
    for why, want in (("limit", (422, "key")), ("ended", (400, None)), (None, (400, None))):
        status, _, body = await told(long, lambda e: proxy_server.ProxyException(message=e.message, type="invalid_request_error", param=None, code=400), {"petasus_replaced": why})
        check(f"too long for a model that answers for another, {why}", (status, body.get("limit"), body["type"], body["code"], body["message"].partition(" (")[2]),
              (*want, "invalid_request_error", str(want[0]), "the maximum context length, said the server)"))
    stopped = proxy_server.ProxyException(message="The service team/a was stopped by its workspace for now.", type="service_halted", param="model", code=503)
    status, headers, body = await told(stopped, lambda e: e)
    check("a service whose calls were stopped", (status, headers["retry-after"], body["code"], body["type"], body["message"], body["litellm_call_id"]),
          (503, "60", "service_halted", "service_halted", "The service team/a was stopped by its workspace for now.", "number-1"))
    for wait, want in ((95, "95"), (4000, "600"), (None, "60")):
        rests = proxy_server.ProxyException(message="It rests.", type="service_resting", param="model", code=503)
        if wait:
            rests.petasus_wait = wait
        status, headers, body = await told(rests, lambda e: e)
        check(f"a service that rests, and answers in {wait} seconds", (status, headers["retry-after"], body["code"], body["type"], body["message"]),
              (503, want, "service_resting", "service_resting", "It rests."))
    error = ProxyRateLimitError("Rate limit exceeded for api_key: x", {"retry-after": "42", "rate_limited_by": "api_key"})
    status, headers, body = await told(error, lambda e: proxy_exception_from_http_exception(e, {}))
    check("a limit by the minute", (status, headers["retry-after"], headers["rate_limited_by"], headers.get(NUMBER), body["litellm_call_id"], body["message"]),
          (429, "42", "api_key", "number-1", "number-1", "Rate limit exceeded for api_key: x"))


model = ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=model.serve_forever, daemon=True).start()
gateway("whole", whole)
gateway("callback", broken(429, "60"))
gateway("middleware", broken(429, None))
gateway("install", broken(429, None))
asyncio.run(limits())
print("\n".join(wrong) or "errors: each caller is told what to do")
sys.stdout.flush()
os._exit(1 if wrong else 0)
