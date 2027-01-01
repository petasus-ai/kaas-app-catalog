"""Tests in the image that the gateway counts the lengths of the inputs, and which model was chosen for a question
(charts/litellm/files/petasus_counts.py):

    docker run --rm -i --network none -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/counts.py

The gateway runs here with the plugin and a model's server on this machine, which says how long an input was.
"""
import json
import os
import re
import shutil
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
wrong = []


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        said = asked["messages"][0]["content"]
        if "response_format" in asked:
            # The judge's question, which has that of the caller in it.
            tier = "REASONING" if "hard" in json.dumps(asked["messages"][1:]) else "SIMPLE"
            return self.say(200, "application/json", json.dumps({"id": "a", "created": 1, "model": "m", "object": "chat.completion",
                "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
                "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": json.dumps({"tier": tier})}}]}))
        usage = {"prompt_tokens": int(said) if said.isdigit() else 1, "completion_tokens": 1, "total_tokens": 2}
        base = {"id": "a", "created": 1, "model": "m"}
        if said == "easy and long" and asked["model"] == "small":
            status, kind, data = 400, "application/json", json.dumps({"error": {"message": "This model's maximum context length is 8 tokens. However, you requested 9 tokens.", "type": "BadRequestError", "code": 400}})
        elif said == "broken":
            status, kind, data = 400, "application/json", json.dumps({"error": {"message": "no"}})
        elif asked.get("stream"):
            chunks = [{**base, "object": "chat.completion.chunk", "choices": [{"index": 0, "delta": {"content": "pong"}, "finish_reason": None}]},
                      {**base, "object": "chat.completion.chunk", "choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}]},
                      {**base, "object": "chat.completion.chunk", "choices": [], "usage": usage}]
            status, kind, data = 200, "text/event-stream", "".join(f"data: {json.dumps(c)}\n\n" for c in chunks) + "data: [DONE]\n\n"
        else:
            answer = {**base, "object": "chat.completion", "usage": usage, "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": "pong"}}]}
            status, kind, data = 200, "application/json", json.dumps(answer)
        self.say(status, kind, data)

    def say(self, status, kind, data):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data.encode())


def ask(path, body=None):
    request = urllib.request.Request("http://127.0.0.1:4000" + path, json.dumps(body).encode() if body else None,
                                     {"Authorization": "Bearer sk-counts", "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(request, timeout=30) as r:
            return r.status, r.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode()
    except OSError:
        return 0, ""


def counted():
    _, text = ask("/metrics/")
    found = {}
    for name, model, up_to, value in re.findall(r'^petasus_input_(requests|tokens)_total\{requested_model="([^"]*)",up_to="([^"]*)"\} (\S+)$', text, re.M):
        found[name, model, up_to] = float(value)
    return found


def chosen():
    _, text = ask("/metrics/")
    return {(name, model): float(value) for name, model, value in re.findall(r'^petasus_chosen_requests_total\{model="([^"]*)",requested_model="([^"]*)"\} (\S+)$', text, re.M)}


threading.Thread(target=ThreadingHTTPServer(("127.0.0.1", 8000), Server).serve_forever, daemon=True).start()
folder = "/tmp/counts"
os.makedirs(folder)
for name in ("petasus_counts.py", "petasus_hooks.py"):
    shutil.copy("/plugin/" + name, folder)


def entry(name):
    return {"model_name": name, "litellm_params": {"model": "hosted_vllm/" + name.split("/")[1], "api_base": "http://127.0.0.1:8000/v1"}}


CHOICE = {"model_name": "team/auto", "litellm_params": {"model": "auto_router/complexity_router", "complexity_router_default_model": "team/large", "complexity_router_config": {
    "tiers": {"SIMPLE": "team/small", "MEDIUM": "team/small", "COMPLEX": "team/large", "REASONING": "team/large"}, "classifier_type": "llm",
    "classifier_llm_config": {"model": "team/small", "timeout_ms": 5000}, "classifier_fallback": "default_model", "session_affinity": True,
    "max_tokens_from_tier_model": False, "context_compaction": False}}}
with open(folder + "/config.yaml", "w") as f:
    json.dump({"model_list": [{"model_name": "team/qa", "litellm_params": {"model": "hosted_vllm/m", "api_base": "http://127.0.0.1:8000/v1"}}, entry("team/small"), entry("team/large"), CHOICE],
               "litellm_settings": {"callbacks": ["petasus_hooks.handler", "petasus_counts.handler", "prometheus"]}, "general_settings": {"master_key": "sk-counts"}}, f)
log = open("/tmp/log", "w")
run = subprocess.Popen(["litellm", "--port", "4000", "--config", folder + "/config.yaml"], stdout=log, stderr=log, env={**os.environ, "PETASUS_CACHE_SALT_KEY": "k" * 32})
try:
    for _ in range(120):
        if ask("/health/liveliness")[0] == 200 or run.poll() is not None:
            break
        time.sleep(1)
    want = {}
    for said, stream in (("1", False), ("512", False), ("513", True), ("16384", True), ("131072", False), ("131073", False), ("broken", False)):
        status, _ = ask("/v1/chat/completions", {"model": "team/qa", "stream": stream, "messages": [{"role": "user", "content": said}]})
        if status != (400 if said == "broken" else 200):
            wrong.append(f"{said}: {status}")
    ask("/v1/chat/completions", {"model": "no-such-model", "messages": [{"role": "user", "content": "1"}]})
    for up_to, requests, tokens in (("512", 2, 513), ("1024", 1, 513), ("16384", 1, 16384), ("131072", 1, 131072), ("+Inf", 1, 131073)):
        want["requests", "team/qa", up_to], want["tokens", "team/qa", up_to] = requests, tokens
    for _ in range(30):
        got = counted()
        if got == want:
            break
        time.sleep(1)
    if got != want:
        wrong.append(f"counted {got}, want {want}")
    if chosen():
        wrong.append(f"no name has chosen yet: {chosen()}")
    # By the name that was called, and the model that answered. What is too long for the small one, the large one answers. What the judge was asked is in none, and neither is a call of a model by its own name.
    for path, said, stream in (("/v1/chat/completions", "easy one", False), ("/v1/chat/completions", "easy two", True), ("/v1/messages", "easy three", False),
                               ("/v1/chat/completions", "hard one", False), ("/v1/messages", "hard two", False), ("/v1/chat/completions", "easy and long", False)):
        status, text = ask(path, {"model": "team/auto", "stream": stream, "max_tokens": 9, "messages": [{"role": "user", "content": said}]})
        if status != 200:
            wrong.append(f"{path} {said}: {status} {text[:300]}")
    ask("/v1/chat/completions", {"model": "team/large", "messages": [{"role": "user", "content": "1"}]})
    want = {("team/small", "team/auto"): 3, ("team/large", "team/auto"): 3}
    for _ in range(30):
        got = chosen()
        if got == want:
            break
        time.sleep(1)
    time.sleep(2)
    if chosen() != want:
        wrong.append(f"chosen {chosen()}, want {want}")
finally:
    run.terminate()
    run.wait()
if wrong:
    print(*wrong, open("/tmp/log").read()[-5000:], sep="\n")
    sys.exit(1)
print("the lengths of the inputs and the chosen models are counted")
