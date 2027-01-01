# Asks each model of catalog/models through the APIs that the model gateway opens, and says which of them
# answer (make check-apis). It has two parts, each in the image of what it needs:
#
#   serve   in vLLM's image for processors: runs one model, as its file has it. llama.cpp runs its own without this.
#   ask     in LiteLLM's image: registers that model with the gateway as the console does, calls it, and prints
#           its part of catalog/apis/<engine>-<version>.yaml.
#
# hack/models/check-apis.sh runs both, one model after another.
#
# There is no GPU here, so a model has its own tokenizer, chat template and parsers, but only a small part of its
# layers and of their width, and random weights. What it answers makes no sense. That it answers, in which form,
# that a tool call asked for comes as one, that JSON has the schema asked for, and that the gateway refuses a key
# over its limit, is as with the model. What such weights cannot show either way is left out. That it answers well,
# thinks, sees a picture, or calls a tool by itself is for the test on its GPU (hack/try-model).
import json
import os
import sys
import time
import urllib.error
import urllib.request

LENGTH = 4096
# The files of a repository but its weights, as in check-engine.py.
LEAVE_OUT = ["*.safetensors", "*.bin", "*.pth", "*.pt", "*.gguf", "*.h5", "*.msgpack", "*.onnx*", "original/*", "metal/*", "onnx/*",
             "*.png", "*.jpg", "*.mp4"]


def cut(config):
    """Leaves the first layers of a model, with one of each kind it has, a quarter of its width, and few of its experts."""
    for part in (config, config.get("text_config") or {}):
        # A processor has no use for the format of the GPU, and random weights are in none.
        part.pop("quantization_config", None)
        if "num_hidden_layers" not in part:
            continue
        # Some settings have an entry for each layer: a list as long as the model, or an object by the layer's number.
        all_layers = part["num_hidden_layers"]
        by_layer = {key: value for key, value in part.items() if isinstance(value, list) and len(value) == all_layers}
        kinds = [value for key, value in by_layer.items() if key.endswith("layer_types")]
        layers = min(max([2] + [of.index(kind) + 1 for of in kinds for kind in set(of)]), all_layers)
        part["num_hidden_layers"] = layers
        for key, value in by_layer.items():
            part[key] = value[:layers]
        if isinstance(part.get("per_layer_config"), dict):
            part["per_layer_config"] = {at: value for at, value in part["per_layer_config"].items() if int(at) < layers}
        if part.get("num_local_experts"):
            part["num_local_experts"] = min(8, part["num_local_experts"])
        # The tables of the tokens are as wide as the model, and take 8 GB of some. With fewer heads of the same
        # size, all else stays as it is. vLLM's kernels for experts take widths that are multiples of 32.
        wide = ("hidden_size", "num_attention_heads", "num_key_value_heads")
        for by in (4, 2):
            if any(not part.get(key) or part[key] % by for key in wide) or part["hidden_size"] // by % 32:
                continue
            for key in wide:
                part[key] //= by
            if part.get("intermediate_size"):
                part["intermediate_size"] = -(-part["intermediate_size"] // (32 * by)) * 32
            vision = config.get("vision_config") or {}
            if "out_hidden_size" in vision:
                vision["out_hidden_size"] = part["hidden_size"]
            if "depth" in vision and not vision.get("deepstack_visual_indexes"):
                vision["depth"] = 2
            break
    return config


def serve():
    from huggingface_hub import list_repo_files, snapshot_download

    request = json.loads(os.environ["REQUEST"])
    model = "/tmp/model"
    snapshot_download(request["id"], revision=request["revision"], ignore_patterns=LEAVE_OUT, local_dir=model)
    path = os.path.join(model, "config.json")
    with open(path, encoding="utf-8") as f:
        config = cut(json.load(f))
    with open(path, "w", encoding="utf-8") as f:
        json.dump(config, f)
    # Where the weights have Mistral's names, vLLM reads Mistral's configuration instead. Empty ones do.
    for name in list_repo_files(request["id"], revision=request["revision"]):
        if name.startswith("consolidated") and name.endswith(".safetensors"):
            with open(os.path.join(model, name), "wb") as f:
                f.write((2).to_bytes(8, "little") + b"{}")
    path = os.path.join(model, "params.json")
    if os.path.exists(path):
        with open(path, encoding="utf-8") as f:
            params = json.load(f)
        params.pop("quantization", None)
        if "n_layers" in params:
            params["n_layers"] = min(2, params["n_layers"])
        if params.get("moe"):
            params["moe"]["num_experts"] = min(8, params["moe"]["num_experts"])
        with open(path, "w", encoding="utf-8") as f:
            json.dump(params, f)
    args = [a for a in request["args"] if not a.startswith("--max-model-len=")]
    if request.get("tokenizer"):
        args.insert(0, f"--tokenizer={model}/{request['tokenizer']}")
    # Random weights never end a thought, and what was asked for comes after it.
    if any(a.startswith("--reasoning-parser=") for a in args):
        args.append('--default-chat-template-kwargs={"enable_thinking": false}')
    # vLLM has linear attention on a processor in bfloat16 alone, and only some processors have that: with avx512_bf16
    # on x86, or bf16 on ARM. All else runs in float32, on each.
    kinds = (config.get("text_config") or config).get("layer_types") or []
    dtype = "bfloat16" if "linear_attention" in kinds else "float32"
    os.execvp("vllm", ["vllm", "serve", model, "--served-model-name=" + request["id"], "--load-format=dummy",
                       "--host=0.0.0.0", "--port=8000", f"--max-model-len={LENGTH}", *args,
                       "--dtype=" + dtype, "--enforce-eager", f"--kv-cache-memory-bytes={256 << 20}"])


GATEWAY = "http://gateway:4000"
MASTER = os.environ.get("LITELLM_MASTER_KEY", "")
ASK = "Is the light on?"
SCHEMA = {"type": "object", "properties": {"on": {"type": "boolean"}}, "required": ["on"], "additionalProperties": False}
TOOL = {"name": "set_light", "description": "Turns the light on or off."}


def call(path, body, key=MASTER, timeout=300):
    """The status and the text of the answer."""
    request = urllib.request.Request(GATEWAY + path, data=None if body is None else json.dumps(body).encode(), headers={
        "Authorization": "Bearer " + key, "Content-Type": "application/json", "anthropic-version": "2023-06-01"})
    try:
        with urllib.request.urlopen(request, timeout=timeout) as answer:
            return answer.status, answer.read().decode()
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")
    except (urllib.error.URLError, OSError) as e:
        return 0, str(e)


def key(**limits):
    status, text = call("/key/generate", limits)
    if status != 200:
        sys.exit(f"LiteLLM makes no key: {status} {text[:500]}")
    return json.loads(text)["key"]


def events(text):
    """What a stream of server-sent events had."""
    out = []
    for line in text.splitlines():
        if line.startswith("data: ") and line != "data: [DONE]":
            out.append(json.loads(line[len("data: "):]))
    return out


def called(tool, arguments):
    """Whether the tool was called, with arguments that are JSON. Which ones is up to the weights, and these are random."""
    json.loads(arguments)
    return tool == TOOL["name"]


def light(text):
    return isinstance(json.loads(text)["on"], bool)


# What each API is asked, and what its answer has to have. "needs" says it of a plain question, the others of a
# feature: its name, what is added to the question, and what has to be in the answer.
def chat_message(a):
    return a["choices"][0]["message"]


def of_type(items, kind):
    return next(i for i in items if i["type"] == kind)


APIS = [
    {
        "path": "/v1/chat/completions",
        "body": {"messages": [{"role": "user", "content": ASK}], "max_tokens": 32},
        "needs": lambda a: chat_message(a)["role"] == "assistant" and a["usage"]["completion_tokens"] > 0,
        "stream": lambda e: len([1 for c in e if c.get("choices")]) > 1,
        "features": {
            "tools": ({"tools": [{"type": "function", "function": {**TOOL, "parameters": SCHEMA}}],
                       "tool_choice": {"type": "function", "function": {"name": "set_light"}}},
                      lambda a: called((c := chat_message(a)["tool_calls"][0]["function"])["name"], c["arguments"])),
            "json": ({"response_format": {"type": "json_schema", "json_schema": {"name": "light", "schema": SCHEMA, "strict": True}}},
                     lambda a: light(chat_message(a)["content"])),
        },
    },
    {
        "path": "/v1/responses",
        "body": {"input": ASK, "max_output_tokens": 32},
        "needs": lambda a: a["object"] == "response" and a["usage"]["output_tokens"] > 0,
        "stream": lambda e: any(c.get("type") == "response.output_text.delta" for c in e)
        and e[-1]["type"] in ("response.completed", "response.incomplete"),
        "features": {
            "tools": ({"tools": [{"type": "function", **TOOL, "parameters": SCHEMA}], "tool_choice": {"type": "function", "name": "set_light"}},
                      lambda a: called((c := of_type(a["output"], "function_call"))["name"], c["arguments"])),
            "json": ({"text": {"format": {"type": "json_schema", "name": "light", "schema": SCHEMA, "strict": True}}},
                     lambda a: light(of_type(of_type(a["output"], "message")["content"], "output_text")["text"])),
        },
    },
    {
        "path": "/v1/messages",
        "body": {"messages": [{"role": "user", "content": ASK}], "max_tokens": 32},
        "needs": lambda a: a["type"] == "message" and a["usage"]["output_tokens"] > 0,
        "stream": lambda e: any(c.get("type") == "content_block_delta" for c in e) and e[-1]["type"] == "message_stop",
        "features": {
            "tools": ({"tools": [{**TOOL, "input_schema": SCHEMA}], "tool_choice": {"type": "tool", "name": "set_light"}},
                      lambda a: "input" in (c := of_type(a["content"], "tool_use")) and c["name"] == TOOL["name"]),
            "json": ({"output_config": {"format": {"type": "json_schema", "schema": SCHEMA}}},
                     lambda a: light(of_type(a["content"], "text")["text"])),
        },
    },
    {
        "path": "/v1/completions",
        "body": {"prompt": ASK, "max_tokens": 32},
        "needs": lambda a: "text" in a["choices"][0] and a["usage"]["completion_tokens"] > 0,
        "stream": lambda e: len([1 for c in e if c.get("choices")]) > 1,
    },
    {
        "path": "/v1/embeddings",
        "body": {"input": [ASK, "The light is off."]},
        "needs": lambda a: len(a["data"]) == 2 and len(a["data"][0]["embedding"]) > 1,
    },
    {
        "path": "/v1/rerank",
        "body": {"query": ASK, "documents": ["The light is off.", "It rains."]},
        "needs": lambda a: len(a["results"]) == 2 and all("relevance_score" in r for r in a["results"]),
    },
]


def alive(model):
    """Ends the check when the model's server is gone: that is no answer about its APIs."""
    time.sleep(5)
    try:
        urllib.request.urlopen(f"http://{model.removeprefix('check/')}:8000/health", timeout=30).close()
    except OSError as e:
        sys.exit(f"the server of {model} stopped: {e}")


def ask_once(path, body, api_key):
    """The answer, and not the gateway's that it leaves the model alone after the error of the call before."""
    while True:
        status, text = call(path, body, api_key)
        if status == 0 or status >= 500:
            alive(body["model"])
        if status != 429 or "cooldown" not in text:
            return status, text
        time.sleep(2)


# What llama.cpp says with the status 500 where a model of embeddings is asked for an answer. Where it was not started
# for what a call asks, such as an order of texts, it has the status 501.
NO_ANSWERS = "does not support logits computation"


def try_one(what, path, body, needs, api_key):
    """Whether the answer has what it needs. No only when the call is refused: random weights may also call a tool with
    what is no object, or never close a text, and then ten answers say nothing, which is None."""
    for _ in range(10):
        status, text = ask_once(path, body, api_key)
        good, why = None, ""
        if status == 200:
            try:
                good = bool(needs(events(text) if body.get("stream") else json.loads(text))) or None
            except (LookupError, StopIteration, TypeError, ValueError) as e:
                why = f"{type(e).__name__}: {e}"
        elif 400 <= status < 500 or status == 501 or NO_ANSWERS in text:
            good = False
        if good is not None:
            break
    said = {True: "yes", False: "no", None: "not known"}[good]
    print(f"{body['model']} {path} {what}: {said} {status} {why} {'' if good else text[:1500]}", file=sys.stderr, flush=True)
    return good


def follows(body, api_key):
    """Whether a question that names the answer before it is asked with what was said until then."""
    path = "/v1/responses"
    try:
        alone = json.loads(ask_once(path, body, api_key)[1])
        # The gateway writes down an answer some seconds after it.
        time.sleep(20)
        status, text = ask_once(path, {**body, "previous_response_id": alone["id"]}, api_key)
        good = status == 200 and json.loads(text)["usage"]["input_tokens"] > alone["usage"]["input_tokens"]
    except (LookupError, TypeError, ValueError) as e:
        status, text, good = 0, repr(e), False
    print(f"{body['model']} {path} followUp: {'yes' if good else 'no'} {status} {'' if good else text[:600]}", file=sys.stderr, flush=True)
    return good


def refused(path, body, seconds, **limits):
    """Whether a key over the limit is refused, by the limit and not for another reason."""
    api_key = key(**limits)
    end = time.time() + seconds
    while True:
        status, text = ask_once(path, body, api_key)
        if 400 <= status < 500 and ("exceeded" in text.lower() or "limit" in text.lower()):
            return True
        if status != 200 or time.time() > end:
            print(f"{body['model']} {path} {limits}: not refused, {status} {text[:600]}", file=sys.stderr, flush=True)
            return False
        time.sleep(1)


def ask():
    r = json.loads(os.environ["REQUEST"])
    name = "check/" + r["name"]
    # As pkg/modelregistrar of the console adds a model.
    status, text = call("/model/new", {
        "model_name": name,
        "litellm_params": {"model": "hosted_vllm/" + r["id"], "api_base": f"http://{r['name']}:8000/v1",
                           "input_cost_per_token": 1e-6, "output_cost_per_token": 1e-6},
        "model_info": {"id": "check-" + r["name"], "mode": r["kind"]}})
    if status != 200:
        sys.exit(f"LiteLLM does not take {name}: {status} {text[:500]}")
    everything = key()
    # A JSON text is YAML too. It is printed once all of it is known.
    out = []
    out.append(f"- id: {json.dumps(r['id'])}\n  revision: {json.dumps(r['revision'])}\n  args: {json.dumps(r['args'])}\n  apis:")
    for api in APIS:
        path, body = api["path"], {"model": name, **api["body"]}
        good = try_one("answers", path, body, api["needs"], everything)
        if good is None:
            sys.exit(f"{name} answers to {path}, but not as it should")
        out.append(f"  - path: {path}\n    answers: {json.dumps(good)}")
        if not good:
            continue
        features = {}
        if "stream" in api:
            features["stream"] = try_one("stream", path, {**body, "stream": True}, api["stream"], everything)
        room = {"max_output_tokens" if "max_output_tokens" in body else "max_tokens": 256}
        for feature, (more, needs) in api.get("features", {}).items():
            features[feature] = try_one(feature, path, {**body, **more, **room}, needs, everything)
        if path == "/v1/responses":
            features["followUp"] = follows(body, everything)
        features = {name: good for name, good in features.items() if good is not None}
        if features:
            out.append("    features: " + json.dumps(features))
        out.append("    limits: " + json.dumps({
            "requests": refused(path, body, 20, rpm_limit=1),
            "tokens": refused(path, body, 20, tpm_limit=20),
            "month": refused(path, body, 120, max_budget=5e-6, budget_duration="30d"),
        }))
    print("\n".join(out), flush=True)


if __name__ == "__main__":
    {"serve": serve, "ask": ask}[sys.argv[1]]()
