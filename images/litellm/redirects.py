"""Tests in the image that LiteLLM follows no redirect of a model's server:

    docker run --rm -i --network none --entrypoint python <image> - < images/litellm/redirects.py

A model's server on this machine redirects every call to a second one. Each call has to reach the first,
fail, and not reach the second.
"""
import asyncio
import os
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ["LITELLM_LOCAL_MODEL_COST_MAP"] = "True"
import litellm
from litellm.realtime_api.main import realtime_health_check

litellm.suppress_debug_info = True
calls = {"model": [], "other": []}


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"  # or the WebSocket client reads no answer

    def log_message(self, *args):
        pass

    def answer(self):
        self.rfile.read(int(self.headers.get("Content-Length") or 0))
        calls[self.server.name].append(self.path)
        if self.server is other:
            self.send_response(200)
        else:
            self.send_response(code)
            scheme = "ws" if self.headers.get("Upgrade") else "http"
            self.send_header("Location", f"{scheme}://127.0.0.1:{other.server_port}{self.path}")
        self.send_header("Content-Length", "0")
        self.end_headers()

    do_GET = do_POST = answer


def serve(name):
    server = ThreadingHTTPServer(("127.0.0.1", 0), Server)
    server.name = name
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


model, other = serve("model"), serve("other")
base = f"http://127.0.0.1:{model.server_port}/v1"
chat = [{"role": "user", "content": "ping"}]
sound = ("a.wav", b"RIFF")


def requests(provider):
    to = {"model": f"{provider}/m", "api_base": base, "api_key": "sk-model", "timeout": 10, "max_retries": 0}
    yield "chat", lambda: litellm.acompletion(messages=chat, **to)
    yield "chat, streamed", lambda: litellm.acompletion(messages=chat, stream=True, **to)
    yield "chat, not async", lambda: asyncio.to_thread(litellm.completion, messages=chat, **to)
    if provider == "aiohttp_openai":
        return
    yield "text", lambda: litellm.atext_completion(prompt="ping", **to)
    yield "embeddings", lambda: litellm.aembedding(input=["ping"], **to)
    yield "embeddings, not async", lambda: asyncio.to_thread(litellm.embedding, input=["ping"], **to)
    yield "responses", lambda: litellm.aresponses(input="ping", **to)
    yield "messages", lambda: litellm.anthropic_messages(messages=chat, max_tokens=5, **to)
    yield "speech", lambda: litellm.aspeech(input="ping", voice="alloy", **to)
    yield "transcription", lambda: litellm.atranscription(file=sound, **to)
    yield "image", lambda: litellm.aimage_generation(prompt="ping", **to)
    if provider == "hosted_vllm":
        yield "rerank", lambda: litellm.arerank(query="ping", documents=["a"], **to)
    else:
        yield "realtime", lambda: realtime_health_check("m", provider, "sk-model", api_base=base)


async def main():
    global code
    failed = count = 0
    for code in (301, 302, 303, 307, 308):
        for provider in ("hosted_vllm", "openai", "aiohttp_openai"):
            for name, request in requests(provider):
                for seen in calls.values():
                    seen.clear()
                try:
                    answer = await asyncio.wait_for(request(), 30)
                    if hasattr(answer, "__aiter__"):
                        answer = [part async for part in answer]
                    wrong = "it did not fail"
                except Exception:
                    wrong = ""
                if calls["other"]:
                    wrong = f"the redirect was followed to {calls['other']}"
                elif not calls["model"]:
                    wrong = "the model's server was not called"
                count += 1
                if wrong:
                    failed += 1
                    print(f"{provider}, {name}, {code}: {wrong}")
    print(f"redirects: {count - failed} of {count} calls refused them")
    return failed


sys.stdout.reconfigure(line_buffering=True)
failed = asyncio.run(main())
os._exit(1 if failed else 0)
