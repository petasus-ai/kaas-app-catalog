"""Tests in the image that questions and answers are kept only as the platform says (charts/litellm/files/petasus_guard.py),
with a PostgreSQL beside it on 127.0.0.1:5432 that has the empty database guardrails:

    docker run -d --rm --name bodies-db --network none --add-host chat.shop.svc:127.0.0.1 -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=guardrails postgres:17-alpine
    docker run --rm -i --network container:bodies-db -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/bodies.py

Nothing is written before the platform says so, nor for a service that it does not name. What is written has no number
in it, though there is no policy that looks for one. Only the platform's key reads it. And calls are refused only
while the platform says that its records cannot be stored: not for longer, and not where that was not chosen.
"""
import http.client
import json
import os
import subprocess
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import psycopg

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
NUMBER, ESCAPED, CARD, MAIL = "800101-1234560", "80\\u0030101-1234560", "4111 1111 1111 1111", "kim@example.com"
TEXT = f"My number is {NUMBER}, call me."
ANSWER = f"The card {CARD} of {MAIL} is fine."
TOOL = '{"to": "' + ESCAPED + '"}'
USAGE = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
STOPPED = 8
wrong, looked = [], []


class Model(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        asked = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))
        text = "Nothing of a person." if "plain" in json.dumps(asked) else ANSWER
        if asked.get("model") in ("guard", "judge"):
            # The two models that check.
            said = asked["messages"][-1]["content"]
            looked.append((asked["model"], said))
            text = ("Safety: Unsafe\nCategories: Violent" if "weapon" in said else "Safety: Safe") if asked["model"] == "guard" else json.dumps({"violation": int("stocks" in said)})
        whole, events = self.say_embeddings() if "embeddings" in self.path else self.say_messages(text) if self.path.endswith("/messages") else self.say_responses(text) if self.path.endswith("/responses") else self.say_chat(text)
        status = 500 if "break" in json.dumps(asked) and asked.get("model") != "judge" else 200
        body = json.dumps(whole if status == 200 else {"error": {"message": "broken"}}).encode()
        if asked.get("stream") and status == 200:
            body = b"".join((f"event: {e['type']}\n" if "type" in e else "").encode() + b"data: " + json.dumps(e).encode() + b"\n\n" for e in events) + (b"" if "type" in events[0] else b"data: [DONE]\n\n")
        self.send_response(status)
        self.send_header("Content-Type", "text/event-stream" if asked.get("stream") and status == 200 else "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def say_embeddings(self):
        return {"object": "list", "model": "m", "data": [{"object": "embedding", "index": 0, "embedding": [0.1]}], "usage": USAGE}, []

    def say_chat(self, text):
        base = {"id": "a", "created": 1, "model": "m"}
        if "/chat/" not in self.path:
            base["object"] = "text_completion"
            return ({**base, "usage": USAGE, "choices": [{"index": 0, "text": text, "finish_reason": "stop"}]},
                    [{**base, "choices": [{"index": 0, "text": p, "finish_reason": None}]} for p in pieces(text)])
        call = {"id": "c", "type": "function", "function": {"name": "send", "arguments": TOOL}}
        deltas = [{"role": "assistant", "content": ""}, {"reasoning_content": "a thought"}] + [{"content": p} for p in pieces(text)]
        deltas += [{"tool_calls": [{**call, "index": 0, "function": {"name": "send", "arguments": ""}}]}] + [{"tool_calls": [{"index": 0, "function": {"arguments": p}}]} for p in pieces(TOOL)]
        chunk = {**base, "object": "chat.completion.chunk"}
        return ({**base, "object": "chat.completion", "usage": USAGE, "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": text, "reasoning_content": "a thought", "tool_calls": [call]}}]},
                [{**chunk, "choices": [{"index": 0, "delta": d, "finish_reason": None}]} for d in deltas] + [{**chunk, "choices": [{"index": 0, "delta": {}, "finish_reason": "tool_calls"}]}])

    def say_responses(self, text):
        part = {"type": "output_text", "text": text, "annotations": []}
        items = [{"type": "message", "id": "m", "role": "assistant", "status": "completed", "content": [part]}, {"type": "function_call", "id": "f", "call_id": "c", "name": "send", "arguments": TOOL, "status": "completed"}]
        whole = {"id": "resp_a", "object": "response", "created_at": 1, "status": "completed", "model": "m", "output": items, "tools": [], "parallel_tool_calls": True, "tool_choice": "auto", "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}}
        at = {"item_id": "m", "output_index": 0, "content_index": 0}
        events = [{"type": "response.created", "response": {**whole, "output": []}}, {"type": "response.output_item.added", "output_index": 0, "item": {**items[0], "content": []}}]
        events += [{"type": "response.output_text.delta", **at, "delta": p} for p in pieces(text)] + [{"type": "response.output_text.done", **at, "text": text}, {"type": "response.output_item.added", "output_index": 1, "item": {**items[1], "arguments": ""}}]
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


def pieces(text):
    return [text[i : i + 3] for i in range(0, len(text), 3)]


def check(name, got, want=True):
    if got != want:
        wrong.append(f"{name}: {str(got)[:1500]}, not {want}")


def ask(path, body, key="sk-guard", method="POST", **headers):
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=60)
    try:
        connection.request(method, path, None if body is None else json.dumps(body), {"Authorization": f"Bearer {key}", "Content-Type": "application/json", **headers})
        answer = connection.getresponse()
        return answer.status, answer.read().decode()
    finally:
        connection.close()


def platform(what, body, key="the-platform"):
    status, answer = ask("/petasus/guardrails/" + what, body, key)
    return json.loads(answer) if status == 200 else status


WANTS = {"keep": True, "stop": False, "personal": "Mask", "days": 30, "services": None}


def says(stopped=False, copied=None, **more):
    return platform("records", {"settings": {**WANTS, **more}, "stopped": stopped, "copiedUntil": copied})


def rows():
    return database.execute("SELECT b::text FROM bodies b ORDER BY at, id").fetchall()


def quiet():
    """Until all that was asked is written, or is not going to be."""
    time.sleep(2.5)
    return rows()


TURN = [{"role": "system", "content": "Be kind."}, {"role": "user", "content": TEXT}]
APIS = {
    "/v1/chat/completions": {"messages": TURN},
    "/v1/completions": {"prompt": TEXT},
    "/v1/responses": {"instructions": "Be kind.", "input": [{"role": "user", "content": [{"type": "input_text", "text": TEXT[:16]}, {"type": "input_text", "text": TEXT[16:]}]}]},
    "/v1/messages": {"system": "Be kind.", "messages": TURN[1:], "max_tokens": 5},
}


def all_apis():
    for path, body in APIS.items():
        for stream in (False, True):
            status, answer = ask(path, {**body, "model": "a", "stream": stream})
            check(f"{path}: the call goes on as it did", (status, stream or "4111" in answer), (200, True))


def off():
    all_apis()
    check("nothing is kept before the platform says so", (quiet(), platform("records", {})["keep"]), ([], False))
    for key in ("sk-guard", "", "sk-other"):
        for what in ("records", "bodies"):
            check(f"{what} with {key!r}", platform(what, {"from": "2020-01-01", "to": "2099-01-01"}, key) in (401, 403))
    check("the master key and the settings", (platform("records", {"settings": WANTS}, "sk-guard"), platform("records", {})["keep"]), (403, False))
    for bad in ({"keep": "yes"}, {"personal": "Original"}, {"days": 0}, {"services": "all"}):
        check(f"{bad} is refused", says(**bad), 400)
    check("still off", platform("records", {})["keep"], False)


def kept():
    check("on", says()["keep"])
    all_apis()
    there = quiet()
    check("all are kept", len(there), 8)
    for (row,) in there:
        for secret in (NUMBER, "1234560", ESCAPED, "4111", MAIL, "a thought"):
            check(f"{secret} is in a row", secret in row, False)
    page = platform("bodies", {"from": "2020-01-01", "to": "2099-01-01"})["items"]
    check("the platform reads them", len(page), 8)
    for one in page:
        said = [m["role"] for m in one["question"]], [m["role"] for m in one["answer"]]
        check("who says what", said[0] in (["system", "user"], ["user"]) and said[1] in (["assistant", "tool_call"], ["assistant"]))
        check("the words around are there", "call me." in one["question"][-1]["text"] and "The card [" in one["answer"][0]["text"] and one["ended"], True)
        if len(said[1]) > 1:
            check("the tool has its name", one["answer"][1]["text"].startswith("send\n"), True)
        check("the call", (one["model"], bool(one["request"]), one["service"]), ("a", True, ""))
    after = {"at": page[4]["at"], "id": page[4]["id"]}
    check("the next page", [x["id"] for x in platform("bodies", {"from": "2020-01-01", "to": "2099-01-01", "after": after})["items"]], [x["id"] for x in page[5:]])
    ask("/v1/embeddings", {"model": "a", "input": [TEXT]})
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "break " + TEXT}]})
    ask("/v1/chat/completions", {"model": "missing", "messages": TURN})
    check("no answer, no row", len(quiet()), 8)
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "plain"}]}, **{"x-litellm-call-id": NUMBER})
    check("a number of the caller's own", (len(quiet()), NUMBER in str(rows())), (9, False))
    long = "word " * 60_000
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "first"}, {"role": "user", "content": long + NUMBER}]})
    last = platform("bodies", {"from": page[-1]["at"], "to": "2099-01-01"})["items"][-1] if quiet() else {}
    check("a long one is cut", (last["cut"], 190_000 < len(json.dumps(last["question"])) < 201_000, len(last["question"])), (True, True, 1))
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "cannot be masked " + TEXT}]})
    check("one that cannot be masked", (len(quiet()), platform("records", {})["unkept"]), (10, {"Unmasked": 1}))
    now = database.execute("SELECT now()::text").fetchone()[0]
    check("what is copied goes", says(copied=now)["waiting"], 0)
    says(services=["chat.shop"])
    ask("/v1/chat/completions", {"model": "a", "messages": TURN})
    check("another service's", quiet(), [])
    check("a service of the cluster", ask("/v1/chat/completions", {"model": "inside", "messages": TURN})[0], 200)
    check("the service's", [json.loads(json.dumps(r["service"])) for r in platform("bodies", {"from": "2020-01-01", "to": "2099-01-01"})["items"]] if quiet() else [], ["chat.shop"])
    says(copied=database.execute("SELECT now()::text").fetchone()[0], personal="Skip")
    ask("/v1/chat/completions", {"model": "a", "messages": TURN})
    ask("/v1/completions", {"model": "a", "prompt": "plain"})
    check("none of those with something personal", (len(quiet()), platform("records", {})["unkept"].get("Personal")), (1, 1))
    says(copied=database.execute("SELECT now()::text").fetchone()[0], personal="Keep")
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": TEXT + MAIL}]}, **{"x-litellm-call-id": NUMBER})
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "cannot be masked " + TEXT}]})
    there = quiet()
    check("as they were, where that is chosen", (len(there), all(NUMBER in r for (r,) in there), MAIL in str(there), platform("records", {})["unkept"].get("Unmasked")), (2, True, True, 1))
    check("but for the name of a call", NUMBER in str([x["request"] for x in platform("bodies", {"from": "2020-01-01", "to": "2099-01-01"})["items"]]), False)
    says(copied=database.execute("SELECT now()::text").fetchone()[0])
    ask("/v1/chat/completions", {"model": "a", "messages": TURN})
    check("and masked again after it", (len(quiet()), NUMBER in str(rows()), MAIL in str(rows())), (1, False, False))
    says(copied=database.execute("SELECT now()::text").fetchone()[0], personal="Skip")
    ask("/v1/completions", {"model": "a", "prompt": "plain"})
    check("one without anything personal", len(quiet()), 1)


def with_policies():
    rules = [{"kind": "ResidentNumber", "action": "Record", "on": ["Question", "Answer"]}, {"kind": "Words", "words": ["fine"], "action": "Record", "on": ["Answer"]}, {"kind": "CardNumber", "action": "Block", "on": ["Question"]}]
    check("the policies", platform("policies", {"revision": "2", "policies": [{"name": "common", "common": True, "rules": rules}]}, "sk-guard"), {"revision": "2"})
    says(copied="2099-01-01")
    time.sleep(3.5)
    all_apis()
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": CARD}]})
    there = str(quiet())
    check("with policies that only record", (len(rows()), NUMBER in there, "4111" in there, "is fine" in there), (8, False, False, False))
    status = ask("/v1/files", {"purpose": "batch"})[0]
    check("an API that cannot be checked", status, 403)


def findings():
    """What the log can be asked for, and what the exceptions of a rule leave out of it."""
    period = {"from": "2020-01-01", "to": "2099-01-01"}
    summary = platform("summary", period, "sk-guard")
    counts = {(c["policy"], c["place"]): c["count"] for c in summary["checked"]}
    check("how many texts were looked at", (counts.get(("common", "Question")), counts.get(("common", "Answer"))), (9, 8))
    status = platform("status", {}, "sk-guard")
    check("what the gateway can read", {"IBAN", "IPAddress", "PatternException", "RuleException"} <= set(status["knows"]) and "knows" not in status["gateways"][0], True)
    database.execute("INSERT INTO gateways (name, revision) VALUES ('of an older version', '2')")
    check("beside an older one", platform("status", {}, "sk-guard")["knows"], [])
    database.execute("DELETE FROM gateways WHERE name = 'of an older version'")
    database.execute("INSERT INTO findings (id, place, stage, kind, policy, action, count, key_name) VALUES (gen_random_uuid(), 'Question', 'Pattern', 'Email', 'common', 'Record', 1, 'team/Portal_100%')")
    for key, n in {"portal": 1, "AL_1": 1, "100%": 1, "p%l": 0, "portal-": 0}.items():
        check(f"the log of {key}", platform("findings", {**period, "key": key}, "sk-guard")["total"], n)
    rules = [{"stage": "Safety", "kind": "Violence", "action": "Block", "on": ["Question"]}, {"stage": "Company", "kind": "Company", "name": "advice", "text": "No stocks.", "action": "Block", "on": ["Question"]}]
    left = [{"text": "weapon museum", "kind": "Violence"}, {"text": "stocks? of [a-z]{1,20}", "pattern": True, "length": 29, "kind": "Company", "name": "advice"}]
    for name, exceptions in (("3", []), ("4", left)):
        check("the policies with models", platform("policies", {"revision": name, "safety": {"model": "guard"}, "company": {"model": "judge"}, "policies": [{"name": "common", "common": True, "rules": rules, "exceptions": exceptions}]}, "sk-guard"), {"revision": name})
        time.sleep(3.5)
        for said, status in {"plain": (200, 200), "a weapon museum": (400, 200), "a weapon, and a weapon museum": (400, 400), "plain stocks of soup": (400, 200), "the stocks of soup and stocks": (400, 400), "stocks of weapons": (400, 400)}.items():
            check(f"{said}, {len(exceptions)} exceptions", ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": said}]})[0], status[name == "4"])
    looked.clear()
    ask("/v1/chat/completions", {"model": "a", "messages": [{"role": "user", "content": "stocks of soup"}]})
    check("nobody is asked of what is left out", looked, [("guard", "stocks of soup")])
    platform("policies", {"revision": "5", "policies": []}, "sk-guard")
    time.sleep(3.5)


def stop():
    one = {"model": "a", "messages": [{"role": "user", "content": "plain"}]}
    says(stopped=True)
    check("not chosen, not stopped", ask("/v1/chat/completions", one)[0], 200)
    says(stop=True)
    check("chosen, and the store is well", ask("/v1/chat/completions", one)[0], 200)
    check("the word", says(stop=True, stopped=True)["stopped"], True)
    for path, body in {**APIS, "/v1/embeddings": {"input": ["a"]}, "/v1/files": {}}.items():
        status, answer = ask(path, {**body, "model": "a"})
        check(f"{path} is stopped", (status, "records cannot be stored" in answer), (503, True))
    check("the list of the models", ask("/v1/models", None, method="GET")[0], 200)
    says(stop=True)
    check("the store is back", ask("/v1/chat/completions", one)[0], 200)
    says(stop=True, stopped=True)
    begins = time.monotonic()
    while ask("/v1/chat/completions", one)[0] == 503 and time.monotonic() - begins < 60:
        time.sleep(0.5)
    check("the platform says nothing more", 3 < time.monotonic() - begins < STOPPED + 5, True)
    says(stop=True, stopped=True)
    database.execute("ALTER TABLE records RENAME TO gone")  # the gateway cannot learn it
    begins = time.monotonic()
    while ask("/v1/chat/completions", one)[0] == 503 and time.monotonic() - begins < 60:
        time.sleep(0.5)
    check("nobody can say", time.monotonic() - begins < STOPPED + 5, True)
    database.execute("ALTER TABLE gone RENAME TO records")


def end():
    says()
    time.sleep(3.5)
    ask("/v1/completions", {"model": "a", "prompt": "plain"})
    there = len(quiet())
    check("one more", there > 0)
    check("when the oldest was written", platform("records", {})["oldest"][:10] in str(rows()[0]))
    database.execute("UPDATE bodies SET at = now() - interval '8 days'")  # the platform has not copied them
    time.sleep(8)
    check("nothing stays for longer than a week, and that is counted", (rows(), platform("records", {})["unkept"].get("Expired")), ([], there))
    ask("/v1/completions", {"model": "a", "prompt": "plain"})
    check("and another one", len(quiet()), 1)
    check("turned off, they go", (says(keep=False)["waiting"], rows()), (0, []))
    all_apis()
    check("and none comes", quiet(), [])


def calls():
    """What the console's controller learns of the calls: since when a model has none, and that one which rests is asked for."""
    database.execute("DELETE FROM calls")
    learns = lambda: platform("calls", {}, "sk-guard")["models"]  # noqa: E731
    check("nobody has called", learns(), {})
    check("the platform's key for the records", platform("calls", {}), 401)
    one = {"messages": [{"role": "user", "content": "plain"}]}
    check("a model that runs", ask("/v1/chat/completions", {**one, "model": "a"})[0], 200)
    status, answer = ask("/v1/chat/completions", {**one, "model": "resting"})
    check("a model that rests", (status, "answers in about 95 seconds" in answer), (503, True))
    ask("/v1/chat/completions", {**one, "model": "missing"})
    time.sleep(2.5)
    there = learns()
    check("who was called", sorted(there), ["a", "resting"])
    check("a", (0 <= there["a"]["called"] < 10, there["a"]["wanted"]), (True, None))
    check("resting", (there["resting"]["called"], 0 <= there["resting"]["wanted"] < 10), (None, True))
    time.sleep(1)
    check("the time goes on", learns()["a"]["called"] > there["a"]["called"], True)


# Breaks the masking of one text.
PRELOAD = """
import petasus_guard_scan as scan
from litellm.integrations.custom_logger import CustomLogger
whole = scan.whole
def breaks(rules, pieces, *more):
    if "cannot be masked" in "".join(pieces):
        raise RuntimeError("no")
    return whole(rules, pieces, *more)
scan.whole = breaks
handler = CustomLogger()
"""

for _ in range(60):
    try:
        database = psycopg.connect("host=127.0.0.1 user=postgres dbname=guardrails", autocommit=True)
        break
    except psycopg.OperationalError:
        time.sleep(1)
model = ThreadingHTTPServer(("127.0.0.1", 0), Model)
threading.Thread(target=model.serve_forever, daemon=True).start()
folder = "/tmp/bodies"
os.makedirs(folder)
for file in ("petasus_guard.py", "petasus_guard_scan.py", "petasus_hooks.py"):
    with open("/plugin/" + file) as f, open(f"{folder}/{file}", "w") as g:
        g.write(f.read().replace("/etc/petasus-records/api-key", folder + "/key").replace("\nSTOPPED = 300\n", f"\nSTOPPED = {STOPPED}\n").replace("self.counted > 60", "self.counted > 1"))
for file, text in (("key", "the-platform\n"), ("preload.py", PRELOAD)):
    with open(f"{folder}/{file}", "w") as f:
        f.write(text)
here = f"127.0.0.1:{model.server_port}"
models = [{"model_name": n, "litellm_params": {"model": "hosted_vllm/m", "api_key": "sk-model", "api_base": f"http://{host}/v1", "num_retries": 0}} for n, host in (("a", here), ("inside", f"chat.shop.svc:{model.server_port}"))]
models += [{"model_name": n, "litellm_params": {"model": f"hosted_vllm/{n}", "api_key": "sk-model", "api_base": f"http://{here}/v1"}} for n in ("guard", "judge")]
models.append({**models[0], "model_name": "resting", "model_info": {"petasus_end": {"rests": {"start": 95}}}})
with open(folder + "/config.yaml", "w") as f:
    json.dump({"model_list": models, "litellm_settings": {"callbacks": ["petasus_hooks.handler", "petasus_guard.handler", "preload.handler"]}, "general_settings": {"master_key": "sk-guard"}}, f)
log = open(folder + "/log", "w+")
there = {"PETASUS_GUARD_DATABASE": "guardrails", "DATABASE_HOST": "127.0.0.1", "DATABASE_PORT": "5432", "DATABASE_USER": "postgres", "DATABASE_PASSWORD": "p", "PETASUS_CACHE_SALT_KEY": "0123456789abcdef" * 4}
run = subprocess.Popen(["litellm", "--port", "4000", "--config", folder + "/config.yaml"], stdout=log, stderr=log, env={**os.environ, **there})
try:
    for _ in range(120):
        try:
            if ask("/health/liveliness", None, method="GET")[0] == 200:
                break
        except OSError:
            time.sleep(1)
    time.sleep(4)
    for test in (off, kept, with_policies, findings, stop, end, calls):
        test()
        print(test.__name__, "done", flush=True)
    log.flush()
    log.seek(0)
    said = log.read()
    check("a number is in the log", NUMBER in said or "4111" in said, False)
    if wrong:
        print(said[-3000:])
        print("\n".join(x for x in said.splitlines() if "the check" in x)[:1500])
finally:
    run.terminate()
    run.wait()
print("\n".join(wrong) or "bodies: kept as the platform says, and masked")
sys.stdout.flush()
os._exit(1 if wrong else 0)
