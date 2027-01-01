# A try of charts/vllm/files/petasus_adapters.py with a real vLLM, on a processor and with a model of a few random
# weights: adapters come and go, and the server stays the same. make check-adapters runs it. It says nothing of a GPU.
import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

KEY = "the-models-key"
TOP = tempfile.mkdtemp()
MODEL, VOLUME, HOME = (os.path.join(TOP, name) for name in ("model", "volume", "home"))
LIST, ARGS, RESULT = os.path.join(TOP, "adapters.json"), os.path.join(HOME, "adapters.args"), os.path.join(HOME, "adapters.json")


def model():
    import torch
    from tokenizers import Tokenizer, models, pre_tokenizers
    from transformers import LlamaConfig, LlamaForCausalLM, PreTrainedTokenizerFast

    words = {"<s>": 0, "</s>": 1, "<unk>": 2, **{f"w{i}": i for i in range(3, 320)}}
    tokenizer = Tokenizer(models.WordLevel(words, unk_token="<unk>"))
    tokenizer.pre_tokenizer = pre_tokenizers.Whitespace()
    PreTrainedTokenizerFast(tokenizer_object=tokenizer, bos_token="<s>", eos_token="</s>", unk_token="<unk>").save_pretrained(MODEL)
    torch.manual_seed(1)
    LlamaForCausalLM(LlamaConfig(vocab_size=320, hidden_size=64, intermediate_size=128, num_hidden_layers=2, num_attention_heads=2,
                                 num_key_value_heads=2, max_position_embeddings=512, bos_token_id=0, eos_token_id=1)).to(torch.float32).save_pretrained(MODEL)


def adapter(name, base="org/model", seed=1, rank=8):
    import torch
    from safetensors.torch import save_file

    torch.manual_seed(seed)
    directory = os.path.join(VOLUME, name)
    os.makedirs(directory, exist_ok=True)
    with open(os.path.join(directory, "adapter_config.json"), "w") as f:
        json.dump({"peft_type": "LORA", "base_model_name_or_path": base, "r": rank, "lora_alpha": 64, "target_modules": ["q_proj"], "task_type": "CAUSAL_LM", "bias": "none"}, f)
    save_file({f"base_model.model.model.layers.{i}.self_attn.q_proj.lora_{part}.weight": torch.randn(*shape) * 3
               for i in range(2) for part, shape in (("A", (rank, 64)), ("B", (64, rank)))}, os.path.join(directory, "adapter_model.safetensors"))


def wants(*names):
    # As Kubernetes changes a ConfigMap: another file in the place of this one.
    with open(LIST + ".new", "w") as f:
        json.dump([{"name": name, "path": path} for name, path in names], f)
    os.replace(LIST + ".new", LIST)


def ask(path, body=None, key=KEY, host="127.0.0.1", method=None):
    request = urllib.request.Request(f"http://{host}:8000{path}", data=None if body is None else json.dumps(body).encode(), method=method)
    request.add_header("Content-Type", "application/json")
    if key:
        request.add_header("Authorization", f"Bearer {key}")
    try:
        with urllib.request.urlopen(request, timeout=120) as answer:
            text = answer.read()
            return answer.status, json.loads(text) if text[:1] in (b"{", b"[") else text.decode()
    except urllib.error.HTTPError as error:
        return error.code, None


def until(true, seconds, what, server):
    end = time.time() + seconds
    while time.time() < end and server.poll() is None:
        try:
            if true():
                return
        except OSError:
            pass
        time.sleep(1)
    sys.exit(f"FAILED: {what}: {'vLLM has stopped' if server.poll() is not None else ask('/v1/petasus/adapters')}")


def expect(true, what):
    if not true:
        sys.exit(f"FAILED: {what}")
    print("ok", what, flush=True)


def says(served, refused):
    status, state = ask("/v1/petasus/adapters")
    return status == 200 and sorted(state["served"]) == sorted(served) and {r["name"]: r["code"] for r in state["refused"]} == refused


def answer(name):
    status, out = ask("/v1/completions", {"model": name, "prompt": "w10 w11 w12 w13 w14 w15 w16 w17 w18 w19", "max_tokens": 12, "temperature": 0, "ignore_eos": True})
    return out["choices"][0]["text"] if status == 200 else status


def main():
    os.makedirs(HOME)
    model()
    adapter("one")
    adapter("two", seed=2)
    adapter("other", base="org/another")
    wants(("one", "one"))
    env = {**os.environ, "VLLM_API_KEY": KEY, "ADAPTER_LIST": LIST, "ADAPTER_ARGS": ARGS, "ADAPTER_RESULT": RESULT, "ADAPTER_ROOT": VOLUME, "ADAPTER_MAX_RANK": "16",
           "ADAPTER_MAX_LORAS": "1", "MODEL_ID": "org/model", "VLLM_ALLOW_RUNTIME_LORA_UPDATING": "True", "HF_HUB_OFFLINE": "1", "VLLM_CPU_KVCACHE_SPACE": "1"}
    args = [MODEL, "--served-model-name=m", "--max-model-len=256", "--dtype=float32"]
    subprocess.run([sys.executable, "-P", "/files/check-adapters.py", *args], env=env, check=True)
    log = open(os.path.join(TOP, "log"), "w")
    server = subprocess.Popen(["vllm", "serve", *args, *open(ARGS).read().split()], env=env, stdout=log, stderr=log)
    watch = subprocess.Popen([sys.executable, "-P", "/petasus/petasus_adapters.py", MODEL], env=env)
    try:
        until(lambda: says(["one"], {}), 400, "the adapter of the start", server)
        base, one = answer("m"), answer("one")
        expect(base != one and isinstance(one, str), "the adapter of the start answers in its own way")
        wants(("one", "one"), ("two", "two"), ("other", "other"), ("gone", "gone"))
        until(lambda: says(["one", "two"], {"other": "baseModel", "gone": "missing"}), 60, "one more, and two that are left out", server)
        two = answer("two")
        expect(two not in (base, one, 404), "one that came while it runs answers in its own way")
        expect(answer("other") == 404, "one of another model is not there")
        wants(("two", "two"))
        until(lambda: says(["two"], {}), 60, "one goes", server)
        expect(answer("one") == 404 and answer("two") == two and answer("m") == base, "the others answer as before")
        adapter("one", seed=3)
        wants(("one", "one"), ("two", "two"))
        until(lambda: says(["two"], {"one": "changed"}), 60, "other weights in the directory of before wait for a start", server)
        wants()
        until(lambda: says([], {}), 60, "none", server)
        expect(server.poll() is None, "the server is the one that was started")
        away = socket.gethostbyname(socket.gethostname())
        expect(not away.startswith("127."), "the container has an address")
        load = {"lora_name": "x", "lora_path": os.path.join(VOLUME, "two")}
        for path in ("/v1/load_lora_adapter", "/v1/unload_lora_adapter", "//v1/load_lora_adapter/", "/adapters"):
            expect(ask(path, load, host=away)[0] == 404, f"{path} is closed to others, with the key too")
        expect(ask("/adapters/two", host=away, method="DELETE")[0] == 404 and ask("/adapters", {"name": "x", "src": "y"}, key="")[0] == 404, "the other names of it too")
        expect(ask("/v1/petasus/adapters", key="")[0] == 401 and ask("/v1/petasus/adapters", key="x")[0] == 401, "what came of them needs the key")
        expect(ask("/v1/models", host=away)[0] == 200 and ask("/v1/models", host=away, key="")[0] == 401 and ask("/health", key="")[0] == 200, "all else is as before")
    except BaseException:
        log.flush()
        lines = open(os.path.join(TOP, "log")).readlines()
        print("".join([line for line in lines if "Error" in line][-10:] + lines[-20:]), flush=True)
        raise
    finally:
        watch.kill()
        server.terminate()
        server.wait(60)
    print("OK", flush=True)


if __name__ == "__main__":
    main()
