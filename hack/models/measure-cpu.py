#!/usr/bin/env python3
"""Measures the sizes of the models that run on processors alone (cpu.sizes of catalog/models), and prints what goes under
`measured` of each. It needs Docker and a Linux machine with more cores than the largest size, and nothing else to do:

  go run ./hack/models -sizes gemma-4-e2b-it | hack/models/measure-cpu.py <directory for the files> [first core]

It runs llama.cpp as charts/llama-cpp does, on cores of its own, and asks it in turn and in parallel: a chat model for 128
tokens, with 132 and 825 tokens in; a model that makes vectors for a question of 15 tokens, a piece of a document of 220, and 32
such pieces in one request. Numbers of tokens are those of the model, so they differ a little from one to the next."""
import datetime
import hashlib
import json
import os
import platform
import statistics
import subprocess
import sys
import threading
import time
import urllib.request

NAME, PORT, KEY = "measure-cpu", 18000, "measure"
# 75 tokens of a model that knows Korean, more or less.
TEXT = ("쿠버네티스는 컨테이너로 만든 애플리케이션을 여러 노드에 배치하고 관리하는 오픈 소스 시스템이다. 사용자는 원하는 상태를 선언하고, 컨트롤러는 실제 상태를 그 상태에 맞춘다. "
        "파드는 가장 작은 배포 단위이며 하나 이상의 컨테이너를 담는다. 서비스는 파드의 주소가 바뀌어도 같은 이름으로 접근하게 해 준다. 볼륨은 파드가 다시 시작되어도 데이터를 지킨다. ")
QUESTION = "남은 연차는 언제까지 쓸 수 있나요?"


def run(*args):
    return subprocess.run(args, capture_output=True, text=True)


def call(path, body=None, timeout=900):
    return urllib.request.urlopen(urllib.request.Request(
        f"http://127.0.0.1:{PORT}{path}", data=None if body is None else json.dumps(body).encode(),
        headers={"Authorization": "Bearer " + KEY, "Content-Type": "application/json"}), timeout=timeout)


def together(n, work):
    """What work(0) to work(n-1) give, done at once, and how long all of it took."""
    out = [None] * n

    def one(i):
        out[i] = work(i)
    threads = [threading.Thread(target=one, args=(i,)) for i in range(n)]
    start = time.time()
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    if None in out:
        sys.exit("a request failed")
    return out, time.time() - start


def chat(prompt, tokens):
    start, first, last, usage = time.time(), None, None, None
    for line in call("/v1/chat/completions", {"model": "m", "messages": [{"role": "user", "content": prompt}], "max_tokens": tokens, "ignore_eos": True,
                                              "temperature": 0, "stream": True, "stream_options": {"include_usage": True}}):
        line = line.decode().strip()
        if not line.startswith("data: ") or line == "data: [DONE]":
            continue
        part = json.loads(line[6:])
        usage = part.get("usage") or usage
        if part["choices"] and part["choices"][0]["delta"].get("content"):
            last = time.time()
            first = first or last
    return {"ttft": first - start, "each": (usage["completion_tokens"] - 1) / (last - first), "in": usage["prompt_tokens"], "out": usage["completion_tokens"]}


def chat_speeds():
    chat("안녕하세요", 8)
    out, salt = [], 0
    for times in (1, 8):
        for n in (1, 4):
            # Each prompt begins in another way, so that none is in the cache.
            salt += 10
            got, wall = together(n, lambda i: chat(f"[{salt + i}번 문서] {TEXT * times}\n위 글을 바탕으로 쿠버네티스를 자세히 설명해 주세요.", 128))
            out.append({"inputTokens": got[0]["in"], "outputTokens": 128, "parallel": n, "ttftMs": round(statistics.median(g["ttft"] for g in got) * 1000),
                        "tokensPerSecond": round(statistics.median(g["each"] for g in got), 1), "totalTokensPerSecond": round(sum(g["out"] for g in got) / wall, 1)})
    return out


def embed(texts):
    start = time.time()
    answer = json.load(call("/v1/embeddings", {"model": "m", "input": texts}))
    return answer["usage"]["prompt_tokens"], time.time() - start


def vector_speeds():
    embed([QUESTION])
    out = []
    for text in (QUESTION, TEXT * 2):
        for n in (1, 4):
            times, tokens, end = [], [], time.time() + 12

            def work(i):
                j = 0
                while time.time() < end:
                    used, took = embed([f"{i}-{j} {text}"])
                    times.append(took)
                    tokens.append(used)
                    j += 1
                return j
            _, wall = together(n, work)
            out.append({"inputTokens": round(statistics.mean(tokens)), "parallel": n, "requestMs": round(statistics.median(times) * 1000),
                        "textsPerSecond": round(len(times) / wall, 2)})
    used, took = embed([f"{i} {TEXT * 2}" for i in range(32)])
    out.append({"inputTokens": round(used / 32), "parallel": 1, "texts": 32, "requestMs": round(took * 1000), "textsPerSecond": round(32 / took, 2)})
    return out


def fetch(model, where):
    path = os.path.join(where, model["file"])
    if not os.path.exists(path):
        with urllib.request.urlopen(f"https://huggingface.co/{model['id']}/resolve/{model['revision']}/{model['file']}") as src, open(path + ".part", "wb") as to:
            while block := src.read(1 << 20):
                to.write(block)
        os.rename(path + ".part", path)
    with open(path, "rb") as f:
        found = hashlib.file_digest(f, "sha256").hexdigest()
    if found != model["sha256"]:
        sys.exit(f"{path} has the sum {found}, not {model['sha256']}")


def measure(model, size, where, first):
    run("docker", "rm", "-f", NAME)
    memory = size["memory"].removesuffix("Gi") + "g"
    started = time.time()
    made = run("docker", "run", "-d", "--name", NAME, "--cpus", str(size["cpu"]), "--cpuset-cpus", f"{first}-{first + size['cpu'] - 1}", "--memory", memory,
               "--memory-swap", memory, "-v", f"{os.path.abspath(where)}:/models:ro", "-p", f"127.0.0.1:{PORT}:8000", model["image"],
               "--model", "/models/" + model["file"], "--alias", "m", "--host", "0.0.0.0", "--port", "8000", "--api-key", KEY, "--metrics",
               "--threads", str(size["cpu"]), *model["args"])
    if made.returncode:
        sys.exit(made.stderr)
    group, most, done = f"/sys/fs/cgroup/system.slice/docker-{made.stdout.strip()}.scope/memory.stat", [0], threading.Event()

    def watch():
        while not done.wait(0.3):
            try:
                with open(group) as f:
                    stat = dict(line.split() for line in f)
                most[0] = max(most[0], int(stat["anon"]) + int(stat["shmem"]))
            except OSError:
                pass
    threading.Thread(target=watch, daemon=True).start()
    try:
        while True:
            try:
                call("/health", timeout=3)
                break
            except OSError:
                if time.time() - started > 900 or run("docker", "inspect", "-f", "{{.State.Running}}", NAME).stdout.strip() != "true":
                    sys.exit(run("docker", "logs", "--tail", "50", NAME).stderr)
                time.sleep(0.2)
        start = time.time() - started
        speeds = chat_speeds() if model["kind"] == "chat" else vector_speeds()
    finally:
        done.set()
        run("docker", "rm", "-f", NAME)
    with open("/proc/cpuinfo") as f:
        info = f.read()
    field = {line.split(":")[0].strip(): line.split(":", 1)[1].strip() for line in info.splitlines() if ":" in line}
    flags = field.get("flags", field.get("Features", "")).split()
    use = next((name for flag, name in (("avx512f", "AVX-512"), ("avx2", "AVX2"), ("sve", "SVE"), ("asimddp", "NEON dotprod"), ("asimd", "NEON")) if flag in flags), "")
    return {"of": size["of"], "date": datetime.date.today().isoformat(), "processor": field.get("model name", ""),
            "architecture": {"x86_64": "amd64", "aarch64": "arm64"}[platform.machine()], "instructions": use, "engineVersion": model["engineVersion"],
            "startSeconds": round(start, 1), "memoryGiB": round(most[0] / 2**30, 2), "speeds": speeds}


def main():
    where, first = sys.argv[1], int(sys.argv[2]) if len(sys.argv) > 2 else 0
    for line in sys.stdin:
        model = json.loads(line)
        fetch(model, where)
        for size in model["sizes"]:
            got = measure(model, size, where, first)
            speeds = got.pop("speeds")
            print(f"# {model['name']}, {size['intent']}\nmeasured:")
            # A JSON value is YAML too.
            for key, value in got.items():
                print(f"  {key}: {json.dumps(value)}")
            print("  speeds:")
            for s in speeds:
                print("  - {" + ", ".join(f"{k}: {v}" for k, v in s.items()) + "}", flush=True)


if __name__ == "__main__":
    main()
