"""Tests in the image that no address in a call reaches a model's server (charts/litellm/files/petasus_media.py):

    docker run --rm -i --network none -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/media.py

The gateway runs here with the callbacks of the chart, and a model whose server is on this machine too and writes down
what it is asked. A call with an address has to end with 400 and never come there, and one with the thing itself, or with
an address that nobody opens, has to come there.
"""
import http.client
import json
import os
import shutil
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
PICTURE = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
INSIDE = "http://10.96.0.1/secret"
asked, wrong = [], []


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        asked.append(self.rfile.read(int(self.headers.get("Content-Length") or 0)).decode())
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        if "embeddings" in self.path:
            answer = {"object": "list", "model": "m", "data": [{"object": "embedding", "index": 0, "embedding": [0.1]}], "usage": usage}
        elif "rerank" in self.path:
            answer = {"id": "a", "results": [{"index": 0, "relevance_score": 0.5}], "usage": usage}
        elif "responses" in self.path:
            answer = {"id": "resp_a", "object": "response", "created_at": 1, "model": "m", "status": "completed", "output": [
                {"type": "message", "id": "a", "role": "assistant", "status": "completed",
                 "content": [{"type": "output_text", "text": "pong", "annotations": []}]}],
                "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
        else:
            answer = {"id": "a", "object": "chat.completion", "created": 1, "model": "m", "usage": usage,
                      "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": "pong"}}]}
        body = json.dumps(answer).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def ask(method, path, body=None):
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=60)
    try:
        connection.request(method, path, None if body is None else json.dumps(body),
                           {"Authorization": "Bearer sk-media", "Content-Type": "application/json"})
        answer = connection.getresponse()
        return answer.status, answer.read().decode()
    finally:
        connection.close()


def user(*parts):
    return {"messages": [{"role": "user", "content": [{"type": "text", "text": "see " + INSIDE}, *parts]}]}


CHAT, MESSAGES, RESPONSES = "/v1/chat/completions", "/v1/messages", "/v1/responses"
TOOL = {"name": "open", "description": "opens", "input_schema": {"type": "object", "properties": {"image_url": {"type": "string"}}}}


def refused(at):
    """Calls with the address, by what they are."""
    return {
        "a picture": (CHAT, user({"type": "image_url", "image_url": {"url": at}})),
        "a picture as a text": (CHAT, user({"type": "image_url", "image_url": at})),
        "a picture without a type": (CHAT, user({"image_url": at})),
        "a picture with the type of a text": (CHAT, user({"type": "text", "text": "x", "uuid": "u", "image_url": {"url": at}})),
        "a video": (CHAT, user({"type": "video_url", "video_url": {"url": at}})),
        "a sound": (CHAT, user({"type": "audio_url", "audio_url": {"url": at}})),
        "a file": (CHAT, user({"type": "file", "file": {"file_id": at}})),
        "a file's data": (CHAT, user({"type": "file", "file": {"file_data": at}})),
        "an answer of a tool": (CHAT, {"messages": [
            {"role": "user", "content": "x"}, {"role": "tool", "tool_call_id": "a", "content": [{"type": "image_url", "image_url": {"url": at}}]}]}),
        "extra_body": (CHAT, {"messages": [{"role": "user", "content": "x"}], "extra_body": user({"image_url": at})}),
        "Anthropic's picture": (MESSAGES, {"max_tokens": 5, **user({"type": "image", "source": {"type": "url", "url": at}})}),
        "Anthropic's document": (MESSAGES, {"max_tokens": 5, **user({"type": "document", "source": {"type": "url", "url": at}})}),
        "Anthropic's answer of a tool": (MESSAGES, {"max_tokens": 5, **user({"type": "tool_result", "tool_use_id": "a", "content": [
            {"type": "image", "source": {"type": "url", "url": at}}]})}),
        "a picture of the Responses API": (RESPONSES, {"input": [{"role": "user", "content": [{"type": "input_image", "image_url": at}]}]}),
        "a file of the Responses API": (RESPONSES, {"input": [{"role": "user", "content": [{"type": "input_file", "file_url": at}]}]}),
        "a picture to embed": ("/v1/embeddings", {"input": "x", **user({"type": "image_url", "image_url": {"url": at}})}),
        "a picture to rank": ("/v1/rerank", {"query": "x", "documents": [{"content": [{"type": "image_url", "image_url": {"url": at}}]}]}),
    }


allowed = {
    "an address in a text": (CHAT, user()),
    "a picture inside": (CHAT, user({"type": "image_url", "image_url": {"url": PICTURE}})),
    "Anthropic's picture inside": (MESSAGES, {"max_tokens": 5, **user({"type": "image", "source": {
        "type": "base64", "media_type": "image/png", "data": PICTURE.split(",")[1]}})}),
    "a tool with an address for itself": (MESSAGES, {"max_tokens": 5, "tools": [TOOL], "messages": [
        {"role": "user", "content": "x"},
        {"role": "assistant", "content": [{"type": "tool_use", "id": "a", "name": "open", "input": {"image_url": INSIDE}}]},
        {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "a", "content": "done"}]}]}),
    "metadata": (CHAT, {**user(), "metadata": {"source": {"url": INSIDE}}}),
    "a text to embed": ("/v1/embeddings", {"input": "see " + INSIDE}),
}


def test():
    for at in (INSIDE, " HTTPS://10.96.0.1/x", "file:///etc/passwd"):
        for name, (path, body) in refused(at).items():
            before = len(asked)
            status, text = ask("POST", path, {**body, "model": "m"})
            if status != 400 or "data: URLs" not in text or len(asked) != before:
                wrong.append(f"{name}, {at}: {status}, asked the server {len(asked) - before} times: {text[:200]}")
    for name, (path, body) in allowed.items():
        before = len(asked)
        status, text = ask("POST", path, {**body, "model": "m"})
        if status != 200 or len(asked) != before + 1:
            wrong.append(f"{name}: {status}, asked the server {len(asked) - before} times: {text[:300]}")
    if PICTURE not in "".join(asked):
        wrong.append("the picture inside did not come to the server")


model = ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=model.serve_forever, daemon=True).start()
folder = "/tmp/media"
os.makedirs(folder)
for name in ("petasus_errors.py", "petasus_media.py"):
    shutil.copy("/plugin/" + name, folder)
with open(folder + "/config.yaml", "w") as f:
    json.dump({"model_list": [{"model_name": "m", "litellm_params": {
                   "model": "hosted_vllm/m", "api_key": "sk-model", "num_retries": 0, "api_base": f"http://127.0.0.1:{model.server_port}/v1"}}],
               "litellm_settings": {"callbacks": ["petasus_errors.handler", "petasus_media.handler"]},
               "general_settings": {"master_key": "sk-media"}}, f)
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
print("\n".join(wrong) or f"media: no address reached the server in {len(refused('')) * 3} calls")
sys.stdout.flush()
os._exit(1 if wrong else 0)
