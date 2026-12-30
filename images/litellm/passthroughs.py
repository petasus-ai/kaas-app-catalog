"""Tests in the image that LiteLLM's gateway sends no path of its caller on to a model's server or a provider:

    docker run --rm -i --network none --entrypoint python <image> - < images/litellm/passthroughs.py

The gateway runs here, with a model whose server is on this machine too. Each pass-through that LiteLLM knows
of has to be unknown to it, and reach nothing, while the calls under /v1/ go on.
"""
import http.client
import json
import os
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ["LITELLM_LOCAL_MODEL_COST_MAP"] = "True"
from litellm.proxy._types import LiteLLMRoutes

calls = []


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def answer(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        calls.append(self.path)
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        body = {"id": "a", "object": "chat.completion", "created": 1, "model": "m", "usage": usage}
        if self.path.endswith("/embeddings"):
            body |= {"object": "list", "data": [{"object": "embedding", "index": 0, "embedding": [0.1]}]}
        elif self.path.endswith("/rerank"):
            body |= {"results": [{"index": 0, "relevance_score": 0.5}]}
        elif self.path.endswith("/responses"):
            text = {"type": "output_text", "text": "pong", "annotations": []}
            message = {"type": "message", "id": "b", "role": "assistant", "status": "completed", "content": [text]}
            body |= {"object": "response", "created_at": 1, "status": "completed", "output": [message],
                     "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
        else:
            message = {"role": "assistant", "content": "pong"}
            body |= {"choices": [{"index": 0, "message": message, "text": "pong", "finish_reason": "stop"}]}
        body = json.dumps(body).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = answer


model = ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=model.serve_forever, daemon=True).start()
KEY = "sk-passthroughs"
PORT = 4000
with open("/tmp/config.json", "w") as f:
    base = f"http://127.0.0.1:{model.server_port}/v1"
    params = {"model": "hosted_vllm/m", "api_base": base, "api_key": "sk-model"}
    json.dump({"model_list": [{"model_name": "m", "litellm_params": params}],
               "general_settings": {"master_key": KEY}}, f)


def ask(method, path, body=None, websocket=False):
    """The status of the gateway's answer, and what reached the model's server."""
    calls.clear()
    headers = {"Authorization": f"Bearer {KEY}", "Content-Type": "application/json"}
    if websocket:
        headers |= {"Upgrade": "websocket", "Connection": "Upgrade", "Sec-WebSocket-Version": "13",
                    "Sec-WebSocket-Key": "AAAAAAAAAAAAAAAAAAAAAA=="}
    connection = http.client.HTTPConnection("127.0.0.1", PORT, timeout=60)
    try:
        connection.request(method, path, None if body is None else json.dumps(body), headers)
        return connection.getresponse().status, list(calls)
    finally:
        connection.close()


chat = {"model": "m", "messages": [{"role": "user", "content": "ping"}], "max_tokens": 5}
NORMAL = [
    ("GET", "/v1/models", None),
    ("POST", "/v1/chat/completions", chat),
    ("POST", "/v1/completions", {"model": "m", "prompt": "ping"}),
    ("POST", "/v1/embeddings", {"model": "m", "input": "ping"}),
    ("POST", "/v1/responses", {"model": "m", "input": "ping"}),
    ("POST", "/v1/messages", chat),
    ("POST", "/v1/rerank", {"model": "m", "query": "ping", "documents": ["a"]}),
    ("POST", "/openai/deployments/m/chat/completions", chat),
]
# Where LiteLLM's own list does not have the path itself.
MORE = [
    "/bedrock/model/m/invoke",
    "/azure/openai/deployments/m/chat/completions",
    "/gemini/v1beta/models/m:generateContent",
    "/laya/v1/systemone",
    "/bespoke/v1/systemone",
    "/eu_jev/v1/systemone",
    "/vllm/%2e%2e/metrics",
    "/langfuse/api/public/traces",
    "/antigravity/code-assist/v1internal:generateContent",
]
WEBSOCKETS = ["/vertex_ai/live", "/openai/x", "/openai_passthrough/x", "/deepgram/v1/listen", "/deepgram/v1/speak"]
GROUPS = ["llm_passthrough", "langfuse_passthrough", "codex_passthrough", "cursor_cli_passthrough",
          "antigravity_subscription"]


def test(when):
    wrong = []
    for method, path, body in NORMAL:
        status, seen = ask(method, path, body)
        if status != 200 or bool(seen) == (method == "GET"):
            wrong.append(f"{method} {path}: {status}, and the model's server got {seen}")
    paths = [prefix + "/v1/load_lora_adapter" for prefix in LiteLLMRoutes.mapped_pass_through_routes.value] + MORE
    asked = [(method, path, chat, False) for path in paths for method in ("POST", "GET", "DELETE")]
    asked += [("GET", path, None, True) for path in WEBSOCKETS]
    for method, path, body, websocket in asked:
        status, seen = ask(method, path, body, websocket)
        # A WebSocket's route that is not there answers 403, as a refused one does.
        if status != (403 if websocket else 404) or seen:
            wrong.append(f"{method} {path}: {status}, and the model's server got {seen}")
    print(f"passthroughs, {when}: {len(asked) + len(NORMAL) - len(wrong)} of {len(asked) + len(NORMAL)} calls as expected")
    return wrong


wrong = []
# LiteLLM adds the routes at their first call, or by name (/lazy/warm), or all at its start.
for when, extra in (("added at the first call", {}), ("added at the start", {"LITELLM_DISABLE_LAZY_ROUTES": "true"})):
    log = open("/tmp/gateway.log", "w+")
    gateway = subprocess.Popen(
        ["litellm", "--port", str(PORT), "--config", "/tmp/config.json"], stdout=log, stderr=log,
        env={**os.environ, "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true", **extra},
    )
    for _ in range(120):
        try:
            if ask("GET", "/health/liveliness")[0] == 200:
                break
        except OSError:
            pass
        if gateway.poll() is not None:
            break
        time.sleep(1)
    else:
        gateway.kill()
    if gateway.poll() is not None:
        log.seek(0)
        sys.exit("the gateway did not start:\n" + log.read()[-3000:])
    wrong += test(when)
    if not extra:
        for group in GROUPS:
            status, _ = ask("POST", "/lazy/warm/" + group)
            if status != 200:
                wrong.append(f"/lazy/warm/{group}: {status}")
        wrong += test("asked for by name")
    gateway.terminate()
    gateway.wait()
print("\n".join(wrong))
sys.stdout.flush()
os._exit(1 if wrong else 0)
