"""Tests in the image what the gateway does to a call before a model's server gets it (charts/litellm/files/petasus_hooks.py):

    docker run --rm -i --network none -v "$PWD/charts/litellm/files:/plugin:ro" --entrypoint python <image> - < images/litellm/hooks.py

The gateway runs here with the plugin and a model's server on this machine, which keeps what it is sent. The limits
need a database in a gateway, so the callback is asked by itself for those. Last, a gateway without the key of the
salts sends nothing, and one whose plugin cannot be loaded does not start.
"""
import asyncio
import http.client
import json
import os
import subprocess
import sys
import threading
import time
import types
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

os.environ |= {"LITELLM_LOCAL_MODEL_COST_MAP": "True", "LITELLM_OFFLINE_MODE": "true", "LITELLM_TELEMETRY_DISABLED": "true"}
KEY = "0123456789abcdef" * 4
sent, wrong = [], []
# Writes down where the salt comes up in what LiteLLM gives to a logger that is after the plugin.
LOGGER = """
import json
from litellm.integrations.custom_logger import CustomLogger
class Logger(CustomLogger):
    def look(self, kwargs):
        with open("/tmp/logged", "a") as f:
            f.write(json.dumps({k: kwargs.get(k) for k in ("extra_body", "optional_params", "additional_args")}, default=str) + chr(10))
    async def async_log_success_event(self, kwargs, response_obj, start_time, end_time): self.look(kwargs)
    async def async_log_failure_event(self, kwargs, response_obj, start_time, end_time): self.look(kwargs)
handler = Logger()
"""


class Server(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, *args):
        pass

    def do_POST(self):
        data = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        asked = json.loads(data) if data.startswith(b"{") else {"model": "", "form": data.decode(errors="replace")}
        sent.append((self.path, {k.lower(): v for k, v in self.headers.items()}, asked))
        usage = {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
        status, answer = 200, {"id": "a", "object": "chat.completion", "created": 1, "model": "m", "usage": usage,
                               "choices": [{"index": 0, "finish_reason": "stop", "text": "pong", "message": {"role": "assistant", "content": "pong"}}]}
        if self.path.endswith("/embeddings"):
            answer = {"object": "list", "model": "m", "data": [{"object": "embedding", "index": 0, "embedding": [0.1]}], "usage": usage}
        if self.path.endswith("/responses"):
            answer = {"id": "resp_a", "object": "response", "created_at": 1, "status": "completed", "model": "m", "output": [], "tools": [],
                      "usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}, "parallel_tool_calls": True, "tool_choice": "auto"}
        if self.path.endswith("/messages"):
            answer = {"id": "msg_a", "type": "message", "role": "assistant", "model": "m", "content": [{"type": "text", "text": "pong"}],
                      "stop_reason": "end_turn", "usage": {"input_tokens": 1, "output_tokens": 1}}
        if "response_format" in asked:
            # The question of how hard a question is.
            answer["choices"][0]["message"]["content"] = json.dumps({"tier": "REASONING" if "hard" in json.dumps(asked["messages"][1:]) else "SIMPLE"})
        elif asked["model"] in ("short", "long") and len(data) > {"short": 5000, "long": 50000}[asked["model"]]:
            status, answer = 400, {"object": "error", "message": f"This model's maximum context length is {asked['model']}.", "type": "BadRequestError", "code": 400}
        elif asked["model"] == "broken":
            status, answer = 400, {"error": {"message": "said the server", "code": 400}}
        body = json.dumps(answer).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def check(name, got, want):
    if got != want:
        wrong.append(f"{name}: {got}, not {want}")


def ask(path, body):
    connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=60)
    sent.clear()
    try:
        connection.request("POST", path, json.dumps(body), {"Authorization": "Bearer sk-hooks", "Content-Type": "application/json", "x-tenant-id": "mine"})
        answer = connection.getresponse()
        return answer.status, {k.lower(): v for k, v in answer.getheaders()}, json.loads(answer.read())
    finally:
        connection.close()


def gateway(name, plugin, test, key=KEY):
    """Runs a gateway for a test. Without a test it is one that must not start."""
    folder = "/tmp/" + name
    os.makedirs(folder)
    with open(folder + "/petasus_hooks.py", "w") as f:
        f.write(plugin)
    with open(folder + "/logger.py", "w") as f:
        f.write(LOGGER)
    base = f"http://127.0.0.1:{model.server_port}/v1"

    def entry(name, provider="hosted_vllm", **info):
        return {"model_name": name, "litellm_params": {"model": f"{provider}/{name}", "api_key": "sk-model", "api_base": base, "num_retries": 0}, "model_info": info}

    models = [entry("a"), entry("small"), entry("broken"), entry("other", "openai"), entry("shared", petasus_shared_cache=True), entry("ordered", petasus_priority=True),
              entry("ending", petasus_end={"at": "2099-03-31T15:00:00Z", "replacement": "small", "answer": True, "ended": False}),
              entry("ended", petasus_end={"at": "2026-03-31T15:00:00Z", "replacement": "small", "answer": False, "ended": True}),
              entry("moved", petasus_end={"at": "2026-03-31T15:00:00Z", "replacement": "small", "answer": True, "ended": True}),
              entry("halted", petasus_end={"halted": True}), entry("moved-to-halted", petasus_end={"at": "2026-03-31T15:00:00Z", "replacement": "halted", "answer": True, "ended": True}),
              entry("half", petasus_end={}), entry("half", petasus_end={"halted": True}),
              entry("resting", petasus_end={"rests": {"start": 95}}), entry("woken", petasus_end={"rests": {"start": 95, "woken": "2026-01-01T00:00:00Z"}}),
              entry("night", petasus_end={"rests": {"start": 95, "until": "2099-03-31T15:00:00Z"}})]
    models += [entry("short", max_input_tokens=1000), entry("long", max_input_tokens=10000)]
    for name, small, large in (("auto", "short", "long"), ("auto-long", "long", "short"), ("judge-only", "short", "short")):
        models.append({"model_name": name, "litellm_params": {
            "model": "auto_router/complexity_router", "complexity_router_default_model": large, "complexity_router_config": {
                "tiers": {"SIMPLE": small, "MEDIUM": small, "COMPLEX": large, "REASONING": large}, "classifier_type": "llm",
                "classifier_llm_config": {"model": small, "timeout_ms": 5000}, "classifier_fallback": "default_model", "session_affinity": True,
                "max_tokens_from_tier_model": False, "context_compaction": False}}})
    with open(folder + "/config.yaml", "w") as f:
        json.dump({"model_list": models, "litellm_settings": {"callbacks": ["petasus_hooks.handler", "logger.handler"]}, "router_settings": {"enable_pre_call_checks": True}, "general_settings": {"master_key": "sk-hooks"}}, f)
    log = open(folder + "/log", "w+")
    run = subprocess.Popen(["litellm", "--port", "4000", "--config", folder + "/config.yaml"], stdout=log, stderr=log, env={**os.environ, "PETASUS_CACHE_SALT_KEY": key})
    try:
        for _ in range(120):
            connection = http.client.HTTPConnection("127.0.0.1", 4000, timeout=5)
            try:
                connection.request("GET", "/health/liveliness")
                if connection.getresponse().status == 200:
                    break
            except OSError:
                time.sleep(1)
            finally:
                connection.close()
            if run.poll() is not None:
                break
        else:
            run.kill()
        if test is None:
            check(f"{name}: the gateway runs", run.poll() is None, False)
        elif run.poll() is not None:
            log.seek(0)
            sys.exit("the gateway did not start:\n" + log.read()[-3000:])
        else:
            test()
        log.flush()
        log.seek(0)
        check(f"{name}: the salt is in the log", "cache_salt" in log.read(), False)
    finally:
        run.terminate()
        run.wait()


MINE = {"cache_salt": "mine", "priority": -99, "kv_transfer_params": {"lmcache.tag.a": "mine"}, "vllm_xargs": {"kv_transfer_params": {"remote_host": "mine"}, "a": 1}, "nvext": {"cache_salt": "mine", "use_raw_prompt": True}, "extra_headers": {"X-Tenant-ID": "mine"}, "extra_body": {"cache_salt": "mine", "priority": -99, "kv_transfer_params": {"remote_host": "mine"}}}
CHAT = [{"role": "user", "content": [{"type": "text", "text": "ping"}, {"type": "image_url", "image_url": {"url": "data:image/png;base64,AA=="}, "uuid": "mine"}]}]
APIS = {"/v1/chat/completions": {"messages": CHAT}, "/v1/completions": {"prompt": "ping"}, "/v1/embeddings": {"input": "ping"},
        "/v1/responses": {"input": "ping"}, "/v1/messages": {"messages": [{"role": "user", "content": "ping"}], "max_tokens": 5}}


def whole():
    salts = set()
    for path, body in APIS.items():
        for name in ("a", "broken", "other"):
            status, _, answer = ask(path, {**body, **MINE, "model": name})
            check(f"{path}, {name}", (status, len(sent)), (400 if name == "broken" else 200, 1))
            _, headers, got = sent[-1]
            check(f"{path}, {name}: the caller's own", ("mine" in json.dumps(got), "priority" in got, "x-tenant-id" in headers), (False, False, False))
            salts.add((name == "other", got.get("cache_salt")))
    check("one salt for the caller, and none for a server that is not vLLM", sorted((other, len(s or "")) for other, s in salts), [(False, 64), (True, 0)])
    for path, body in {"/v1/rerank": {"query": "q", "documents": ["a"]}, "/v1/audio/speech": {"input": "ping", "voice": "a"}, "/v1/moderations": {"input": "ping"}}.items():
        status, _, answer = ask(path, {**body, "model": "a"})
        check(f"{path} carries no salt", (status, len(sent), "keep the cache" in json.dumps(answer)), (500, 0, True))
    ask("/v1/rerank", {"query": "q", "documents": ["a"], "model": "shared"})
    check("a model that may share its cache", len(sent), 1)
    status, _, _ = ask("/v1/chat/completions", {**APIS["/v1/chat/completions"], **MINE, "model": "ordered"})
    check("a key without a class has no priority", (status, "priority" in sent[-1][2]), (200, False))

    for path in ("/v1/chat/completions", "/v1/responses", "/v1/messages"):
        status, headers, _ = ask(path, {**APIS[path], "model": "moved"})
        check(f"{path}: the successor answers", (status, [s[2]["model"] for s in sent], headers.get("x-petasus-model"), headers.get("x-petasus-asked-model"), headers.get("x-petasus-replaced")),
              (200, ["small"], "small", "moved", "ended"))
        status, _, answer = ask(path, {**APIS[path], "model": "ended"})
        check(f"{path}: a model that has ended", (status, len(sent), "Call small instead" in json.dumps(answer)), (410, 0, True))
        status, headers, _ = ask(path, {**APIS[path], "model": "ending"})
        check(f"{path}: a model that will end", (status, [s[2]["model"] for s in sent], headers.get("x-petasus-model"), headers.get("sunset"), headers.get("x-petasus-successor-model")),
              (200, ["ending"], None, "Tue, 31 Mar 2099 15:00:00 GMT", "small"))
        for name in ("halted", "moved-to-halted", "half"):
            # An entry without the mark answers too, while the others are written.
            for _ in range(5 if name == "half" else 1):
                status, _, answer = ask(path, {**APIS[path], "model": name})
                check(f"{path}: {name}, whose calls were stopped", (status, len(sent), "was stopped by its workspace for now" in json.dumps(answer)), (503, 0, True))
        # No database is here, which the gateways need to have a model started. images/litellm/bodies.py has one.
        for name, want in (("resting", "rests, and cannot be started for now"), ("woken", "answers in about 10 seconds"), ("night", "rests until 2099-03-31T15:00:00Z. It cannot be started before then")):
            status, _, answer = ask(path, {**APIS[path], "model": name})
            check(f"{path}: {name}, which rests", (status, len(sent), want in json.dumps(answer)), (503, 0, True))
    # Two models by how hard the question is. A word here is a token, and about six letters. What is too long for the
    # small model cannot be judged either, and the default answers.
    for path, shape in {"/v1/chat/completions": lambda text: {"messages": [{"role": "user", "content": text}]}, "/v1/responses": lambda text: {"input": text},
                        "/v1/messages": lambda text: {"messages": [{"role": "user", "content": text}], "max_tokens": 5}}.items():
        for name, words, first, want in (
            ("auto", 10, "easy", ("short", None)), ("auto", 10, "hard", ("long", None)),
            ("auto", 1000, "easy", ("long", "length")), ("auto", 3000, "easy", ("long", None)), ("auto", 1000, "hard", ("long", None)),
            ("auto-long", 1000, "hard", ("long", "length")), ("auto-long", 1000, "easy", ("long", None)),
            ("judge-only", 1000, "easy", (None, None)), ("auto", 60000, "easy", (None, None)), ("auto", 60000, "hard", (None, None)),
        ):
            status, headers, answer = ask(path, {**shape(first + " words" * words), "model": name, "context_window_fallbacks": [{"short": ["other"]}]})
            got = [s[2] for s in sent if "response_format" not in s[2]]
            check(f"{path}, {name}, {words} {first} words", (status, got[-1]["model"] if status == 200 else None, headers.get("x-petasus-replaced")), (200 if want[0] else 400, *want))
            if want[1]:
                check(f"{path}, {name}, {words} words: the names", (headers.get("x-petasus-model"), headers.get("x-petasus-asked-model")), (want[0], name))
            check(f"{path}, {name}, {words} words: what the server gets", any("fallback" in k for g in got for k in g), False)
    # The test of the choice, as the console's registration controller asks for it (pkg/modelregistrar/choicetests.go).
    config = {"tiers": dict.fromkeys(("SIMPLE", "MEDIUM", "COMPLEX", "REASONING"), "long"), "classifier_type": "llm", "classifier_llm_config": {"model": "short", "timeout_ms": 2000},
              "classifier_fallback": "default_model", "session_affinity": True, "max_tokens_from_tier_model": False, "context_compaction": False}
    for text, cause, tier in (("easy words", "llm_classifier", "SIMPLE"), ("hard words", "llm_classifier", "REASONING"), ("easy" + " words" * 3000, "default_model_fallback", None)):
        status, _, answer = ask("/auto_router/test_routing", {"prompt": text, "router_name": "team/auto", "complexity_router_config": config, "default_model": "long"})
        decision = answer.get("routing_decision") or {}
        check(f"a question of a test, {text[:10]}", (status, decision.get("cause"), decision.get("tier") if tier else None), (200, cause, tier))
        check(f"a question of a test, {text[:10]}: no model answers", [s[2]["model"] for s in sent if "response_format" not in s[2]], [])
    time.sleep(3)
    with open("/tmp/logged") as f:
        logged = f.read()
    check("a logger", (logged.count("\n") > 10, "cache_salt" in logged), (True, False))


def without_key():
    status, _, _ = ask("/v1/chat/completions", {"messages": CHAT, "model": "a"})
    check("without the key of the salts", (status, len(sent)), (500, 0))
    status, _, _ = ask("/v1/chat/completions", {"messages": CHAT, "model": "other"})
    check("without the key, a server that is not vLLM", status, 200)


async def limits():
    """Which model answers a key with a smaller model, by what it has used."""
    import litellm
    from litellm.integrations.prometheus import PrometheusLogger
    from litellm.proxy._types import ProxyException, UserAPIKeyAuth

    sys.path.insert(0, "/plugin")
    import petasus_hooks as hooks

    may = {"small"}

    async def may_call(name, auth):
        return name in may

    used = 0

    async def spent(auth):
        if used is None:
            raise ConnectionError
        return used

    # The console's controller computes this too, by the same words.
    hooks.KEY = "0123456789abcdef0123456789abcdef"
    tag = "0123456789abcdef"
    whole = "a" * 64
    check("the salt of a service with a part of its own", [hooks.tagged(whole, info) for info in (None, {}, {"petasus_cache_tag": tag}, {"petasus_cache_tag": tag + "0"}, {"petasus_cache_tag": 1})],
          [whole, whole, "a" * 48 + tag, whole, whole])
    check("the salt of a team", hooks.salt_of({"user_api_key_team_id": "petasus-ws-3f0c2a51-8d1e-4b7a-9c60-5a1f2e7d4b93", "user_api_key_hash": "h"}),
          "eabe97755036b2e91a5cb29330cf6a78929a4a9ec9b252f2b67c35600b525b73")

    # LiteLLM's numbers of a day, of which the console makes the usage and the reports.
    from litellm.integrations.prometheus import PrometheusLogger
    from litellm.proxy._types import ProxyException
    from litellm.proxy.db.db_spend_update_writer import DBSpendUpdateWriter
    from litellm.proxy.utils import PrismaClient

    entries, hooks.entries = hooks.entries, lambda model: [{"model_info": {"petasus_end": {"halted": True}}}]
    try:
        hooks.not_halted("team/a")
    except ProxyException as error:
        stop, error_of_stop = error.message, error
    # The console tells by this class in LiteLLM's metrics that no model failed.
    check("the class of a stop in the metrics", PrometheusLogger._get_exception_class_name(error_of_stop), "ServiceHalted")
    rests = {}
    wanted = []

    async def want(model):
        wanted.append(model)

    table = types.SimpleNamespace(store=types.SimpleNamespace(want=want))
    guard = hooks.guard
    for name, there, mark in (("is called", table, {"start": 95, "until": "2099-03-31T15:00:00Z"}), ("starts", table, {"woken": "2026-01-01T00:00:00Z"}),
                              ("cannot be started before the morning", None, {"start": 95, "until": "2099-03-31T15:00:00Z"}), ("cannot be started", None, {"start": 95})):
        hooks.entries = lambda model, mark=mark: [{"model_info": {}}, {"model_info": {"petasus_end": {"rests": mark}}}]
        hooks.guard = lambda there=there: there
        try:
            await hooks.not_resting("team/a", types.SimpleNamespace(user_id="u"))
        except ProxyException as error:
            rests[name] = error
    check("only a call that finds it at rest starts it", wanted, ["team/a"])
    check("the class of a model that rests in the metrics", {name: (PrometheusLogger._get_exception_class_name(error), error.type) for name, error in rests.items()},
          {**dict.fromkeys(("is called", "starts", "cannot be started before the morning"), ("ServiceResting", "service_resting")), "cannot be started": ("ProxyException", "internal_server_error")})
    check("how long its callers wait", (rests["is called"].petasus_wait, rests["starts"].petasus_wait, rests["cannot be started before the morning"].petasus_wait > 10**9), (95, 10, True))
    hooks.entries, hooks.guard = entries, guard
    database = types.SimpleNamespace(get_request_status=lambda payload: PrismaClient.get_request_status(None, payload))

    async def day(error, as_text=True):
        meta = {"status": "failure", "error_information": error} if error else {"status": "success"}
        row = {"startTime": "2027-01-01T00:00:00+00:00", "api_key": "k", "user": "u", "team_id": "t", "model": "m", "model_group": "team/a", "custom_llm_provider": "hosted_vllm", "call_type": "acompletion",
               "prompt_tokens": 1, "completion_tokens": 1, "spend": 0.0, "endTime": "2027-01-01T00:00:01+00:00", "metadata": json.dumps(meta) if as_text else meta}
        got = await DBSpendUpdateWriter()._common_add_spend_log_transaction_to_daily_transaction(row, database, "team")
        return got["api_requests"], got["successful_requests"], got["failed_requests"]

    for what, error, want in (("went well", None, (1, 1, 0)), ("was refused for a stop", {"error_class": "ProxyException", "error_code": "503", "error_message": stop}, (1, 0, 0)),
                              *((f"was refused as the model {name}", {"error_class": "ProxyException", "error_code": "503", "error_message": error.message}, (1, 0, int(name == "cannot be started"))) for name, error in rests.items()),
                              ("found no database", {"error_class": "ProxyException", "error_code": "503", "error_message": "No connected db."}, (1, 0, 1)),
                              ("has the words of a stop from a model", {"error_class": "InternalServerError", "error_code": "500", "error_message": stop}, (1, 0, 1)),
                              ("failed without a word", {"error_class": "Timeout", "error_code": "408"}, (1, 0, 1))):
        check(f"the numbers of the day of a call that {what}", await day(error), want)
    check("the same of a log that is no text yet", await day({"error_class": "ProxyException", "error_message": stop}, as_text=False), (1, 0, 0))

    def priority(kind="acompletion", key={"petasus_class": "realtime"}, info={"petasus_priority": True}, model="hosted_vllm/m"):
        kwargs = {"model": model, "metadata": {"user_api_key_team_id": "t", "user_api_key_metadata": key}, "model_info": info, "extra_body": {"priority": -99, "top_k": 1}}
        body = hooks.salted(kwargs, kind)["extra_body"]
        check("what else the caller asks for stays", body.get("top_k"), 1)
        return body.get("priority")

    check("the priority of a realtime key", [priority(kind) for kind in ("acompletion", "atext_completion", "aresponses", "anthropic_messages")], [-10] * 4)
    check("that of a batch key", priority(key={"petasus_class": "batch"}), 10)
    for what, got in {"a normal key": priority(key={}), "a key of which nothing is known": priority(key=None), "a class that is none": priority(key={"petasus_class": ["realtime"]}),
                      "an embedding": priority("aembedding"), "a server that takes none": priority(info={}), "a server of which nothing is known": priority(info=None),
                      "a server that is not vLLM": priority(model="openai/m")}.items():
        check(f"{what} has no priority", got, None)

    # The entries of a model whose version changes, in the moment in which not all of them are written yet.
    entries, end = hooks.entries, {"at": "2027-01-01T00:00:00Z"}
    for what, said, want in (("none", [{}, {}], None), ("one", [{}, end], end), ("one that has ended", [end, {}, {**end, "ended": True}], {**end, "ended": True})):
        hooks.entries = lambda name, said=said: [{"model_info": {"petasus_end": x}} for x in said]
        check(f"the end of a model of several entries: {what}", hooks.end_of("m"), want)
    hooks.entries = lambda name: [{"litellm_params": {"kubernetes_pod_discovery": name == "pods"}}]

    def named(call_type="acompletion", token="k", model="pods", **data):
        data = {"model": model, "metadata": {}, **data}
        hooks.keep_together(data, types.SimpleNamespace(token=token), call_type)
        return data["metadata"].get("litellm_caller_session_id")

    for end, want in (({}, 300), ({"start": 95.2}, 96), ({"start": 95, "woken": "2027-01-01T00:00:00Z"}, 35), ({"start": 30, "woken": "2027-01-01T00:00:00Z"}, 10), ({"start": True}, 300)):
        check(f"the seconds that a start takes, {end}", hooks.start_takes(end, datetime(2027, 1, 1, 0, 1, tzinfo=timezone.utc)), want)

    system, first = {"role": "system", "content": "Be short."}, {"role": "user", "content": "One city?"}
    more = [{"role": "assistant", "content": "Seoul"}, {"role": "user", "content": "Another?"}]
    one = named(messages=[system, first])
    check("a conversation has a name, without its text", bool(one) and one.startswith("conversation-") and len(one) == 29, True)
    check("it keeps the name as it grows", named(messages=[system, first, *more]), one)
    check("so it does in the Responses API", named("aresponses", input=[first, *more], instructions="Be short."), named("aresponses", input=[first], instructions="Be short."))
    for what, other in {"of another question": named(messages=[system, more[1]]), "of another system prompt": named(messages=[first]), "of another key": named(token="l", messages=[system, first]),
                        "of Anthropic's API": named("anthropic_messages", system="Be long.", messages=[first])}.items():
        check(f"a conversation {what} has another name", bool(other) and other != one, True)
    for what, got in {"a prompt": named("atext_completion", prompt="One"), "an embedding": named("aembedding", input="One"), "a call without a user": named(messages=[system]), "a model with one pod": named(model="one", messages=[first])}.items():
        check(f"{what} has no name", got, None)
    data = {"model": "pods", "messages": [first], "metadata": {"litellm_caller_session_id": "mine"}}
    hooks.keep_together(data, types.SimpleNamespace(token="k"), "acompletion")
    check("the name that the caller gives stays", data["metadata"], {"litellm_caller_session_id": "mine"})
    hooks.entries = entries

    hooks.may_call, hooks.spent, hooks.end_of = may_call, spent, lambda name: None
    auth = UserAPIKeyAuth(token="t", key_alias="k", metadata={"petasus_overflow": {"model": "small", "from": 10}})

    async def answers(call_type="acompletion", auth=auth, **more):
        data = {"model": "large", "messages": [{"role": "user", "content": "ping"}], "metadata": {}, **more}
        try:
            await hooks.over_limit(data, auth, call_type)
        except litellm.BudgetExceededError as e:
            return "refused", e.entity_type
        return data["model"], data["metadata"].get("petasus_replaced")

    check("below the limit", await answers(), ("large", None))
    used = 10
    check("at the limit", await answers(), ("small", "limit"))
    check("a key without a smaller model", await answers(auth=UserAPIKeyAuth(token="t")), ("large", None))
    tools = [{"type": t, "call_id": "c"} for t in ("function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output")]
    check("a coding tool's calls", await answers("aresponses", input=tools), ("small", "limit"))
    check("embeddings", await answers("aembedding"), ("refused", "key"))
    check("a picture", await answers(messages=CHAT), ("refused", "key"))
    may.clear()
    check("no right to the smaller model", await answers(), ("refused", "key"))
    used = None
    check("the use is not known", await answers(), ("large", None))


model = ThreadingHTTPServer(("127.0.0.1", 0), Server)
threading.Thread(target=model.serve_forever, daemon=True).start()
with open("/plugin/petasus_hooks.py") as f:
    text = f.read()
gateway("whole", text, whole)
gateway("without-key", text, without_key, key="")
gateway("broken", text + "\nraise ValueError('broken')\n", None)
asyncio.run(limits())
print("\n".join(wrong) or "hooks: each call has the salt of its workspace, and goes where it is to")
sys.stdout.flush()
os._exit(1 if wrong else 0)
