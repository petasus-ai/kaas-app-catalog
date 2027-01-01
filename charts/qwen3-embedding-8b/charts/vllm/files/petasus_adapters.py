# LoRA adapters that come and go while vLLM runs (adapters.live). vLLM can load and unload them by two addresses, which
# it calls fit for development alone: whoever has the model's key could name any directory, or a model on the internet.
# So this has two parts. OnlyFromHere, in vLLM's own server (--middleware), lets only the pod itself to these addresses,
# and tells the platform what came of each adapter. main(), a container beside vLLM, reads the list that the chart writes
# into a ConfigMap, checks each adapter as before a start (check-adapters.py), and has vLLM take it or let it go.
import hmac
import json
import os
import sys
import time
import urllib.error
import urllib.request

# The result, as the check before a start writes it: {"served": [...], "refused": [{"name", "code", "values", "reason"}]}.
RESULT = os.environ.get("ADAPTER_RESULT", "/home/vllm/adapters.json")
LOAD, UNLOAD, STATE = "/v1/load_lora_adapter", "/v1/unload_lora_adapter", "/v1/petasus/adapters"
# The names that hosts of SageMaker have for the same, which vLLM opens too, without asking for a key.
OTHERS = "/adapters"
HERE = ("127.0.0.1", "::1")
EVERY = 5
# One that was left out may come to be: its files are still on the way.
AGAIN = 60


class OnlyFromHere:
    """ASGI middleware. It comes before vLLM's own look at the key, and so looks at it itself."""

    def __init__(self, app):
        self.app = app

    async def __call__(self, scope, receive, send):
        if scope["type"] != "http":
            return await self.app(scope, receive, send)
        path = "/" + "/".join(part for part in scope["path"].split("/") if part)
        here = (scope.get("client") or ("",))[0] in HERE
        if path in (LOAD, UNLOAD) and not here or path == OTHERS or path.startswith(OTHERS + "/"):
            return await self.answer(send, 404, {"error": {"message": "Not Found"}})
        if path == STATE:
            if not self.allowed(scope):
                return await self.answer(send, 401, {"error": "Unauthorized"})
            try:
                with open(RESULT, encoding="utf-8") as f:
                    return await self.answer(send, 200, json.load(f))
            except (OSError, ValueError):
                return await self.answer(send, 404, {"error": {"message": "Not Found"}})
        return await self.app(scope, receive, send)

    @staticmethod
    def allowed(scope):
        given = dict(scope["headers"]).get(b"authorization", b"")
        key = os.environ.get("VLLM_API_KEY", "")
        return bool(key) and hmac.compare_digest(given, b"Bearer " + key.encode())

    @staticmethod
    async def answer(send, status, body):
        data = json.dumps(body).encode()
        await send({"type": "http.response.start", "status": status, "headers": [(b"content-type", b"application/json"), (b"content-length", str(len(data)).encode())]})
        await send({"type": "http.response.body", "body": data})


class Refused(Exception):
    """vLLM's own no to an adapter."""


def call(path, body=None):
    request = urllib.request.Request(f"http://127.0.0.1:{os.environ.get('ADAPTER_PORT', '8000')}{path}", data=None if body is None else json.dumps(body).encode())
    request.add_header("Authorization", "Bearer " + os.environ.get("VLLM_API_KEY", ""))
    request.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(request, timeout=600) as answer:
            return answer.read()
    except urllib.error.HTTPError as error:
        if body is not None and error.code < 500:
            text = error.read(2000).decode("utf-8", "replace")
            try:
                text = json.loads(text)["error"]["message"]
            except (ValueError, KeyError, TypeError):
                pass
            raise Refused(" ".join(str(text).split())[:300]) from None
        raise


def loaded():
    """The adapters that vLLM has, with the directory of each."""
    return {m["id"]: m.get("root") for m in json.loads(call("/v1/models"))["data"] if m.get("parent")}


def mark(directory):
    """What tells other files in the same directory: vLLM would go on with parts of answers of those before."""
    out = []
    for name in ("adapter_config.json", "adapter_model.safetensors"):
        stat = os.stat(os.path.join(directory, name))
        out.append((stat.st_size, stat.st_mtime_ns))
    return out


class Watch:
    def __init__(self, check, root, listed):
        # check(adapter, directory) is why it cannot be used, or None.
        self.check, self.root, self.listed = check, root, listed
        self.marks, self.refused, self.tried, self.wrote = {}, {}, {}, None

    def step(self, now):
        with open(self.listed, encoding="utf-8") as f:
            wanted = {a["name"]: a for a in json.load(f)}
        has = loaded()
        place = {name: os.path.join(self.root, a["path"]) for name, a in wanted.items()}
        for name, directory in has.items():
            if place.get(name) != directory:
                call(UNLOAD, {"lora_name": name})
        has = {name: directory for name, directory in has.items() if place.get(name) == directory}
        for name in has:
            # Those of the start were loaded from what is there now, or from before this container started again.
            self.marks.setdefault(has[name], self.mark(has[name]))
        self.refused = {name: no for name, no in self.refused.items() if name in wanted and name not in has and self.tried[name][1] == wanted[name]}
        for name, adapter in wanted.items():
            if name in has or name in self.refused and now - self.tried[name][0] < AGAIN:
                continue
            self.tried[name] = now, adapter
            no = self.take(name, adapter, place[name])
            if no:
                self.refused[name] = no
            else:
                self.refused.pop(name, None)
                has[name] = place[name]
        self.write({"served": [name for name in wanted if name in has], "refused": [{"name": name, "code": no[0], "values": no[1], "reason": no[2][:300]} for name, no in self.refused.items()]})

    @staticmethod
    def mark(directory):
        try:
            return mark(directory)
        except OSError:
            return None

    def take(self, name, adapter, directory):
        try:
            no = self.check(adapter, directory)
        except Exception as error:
            no = "unreadable", {}, f"It cannot be read: {type(error).__name__}: {str(error)[:200]}"
        if no:
            return no
        now = self.mark(directory)
        if self.marks.setdefault(directory, now) != now:
            return "changed", {}, "Its directory had other files since the model started. The model takes these at its next start."
        try:
            call(LOAD, {"lora_name": name, "lora_path": directory})
        except Refused as error:
            return "unsupported", {}, f"vLLM does not take it: {error}"
        print(f"vLLM has taken the adapter {name}", flush=True)
        return None

    def write(self, result):
        if result == self.wrote:
            return
        with open(RESULT + ".new", "w", encoding="utf-8") as f:
            json.dump(result, f)
        os.replace(RESULT + ".new", RESULT)
        self.wrote = result
        print(json.dumps(result), flush=True)


def main():
    import check_adapters

    model, root = sys.argv[1], os.environ["ADAPTER_ROOT"]
    config = {}
    try:
        with open(os.path.join(model, "config.json"), encoding="utf-8") as f:
            config = json.load(f)
    except (OSError, ValueError):
        pass
    weights = check_adapters.weights_of(model)
    # The check before the start gives vLLM no argument for a model that it does not run with adapters.
    able = os.path.getsize(os.environ["ADAPTER_ARGS"]) > 0

    def check(adapter, directory):
        if not able:
            return "model", {}, "vLLM does not run this model with adapters."
        return check_adapters.check(adapter, directory, root, os.environ["MODEL_ID"], config, weights, None)

    watch = Watch(check, root, os.environ["ADAPTER_LIST"])
    said = ""
    while True:
        try:
            watch.step(time.monotonic())
            said = ""
        except (OSError, ValueError, KeyError) as error:
            # vLLM starts, or starts again. It is asked until it answers.
            if said != type(error).__name__:
                said = type(error).__name__
                print(f"vLLM does not answer yet: {said}", flush=True)
        time.sleep(EVERY)


if __name__ == "__main__":
    main()
