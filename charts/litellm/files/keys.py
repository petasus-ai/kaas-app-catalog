# Makes keys in LiteLLM, with the values their Secrets have. A Job runs it after every install and
# upgrade, and a CronJob for the keys of the platform's programs alone, as the keys are in LiteLLM's
# database, which may be emptied or put back to an older state.
#
#   LITELLM_API_KEY           the clients': it may call the paths of LITELLM_API_PATHS, a JSON list, and
#                             those below them, and nothing else. One that is there gets these paths, and
#                             keeps what else the administrator has set, such as models and limits.
#   LITELLM_METRICS_KEY       the monitoring's: it may read /metrics and nothing else.
#   LITELLM_REGISTRATION_KEY  a program's that adds models. LiteLLM lets only an administrator add
#                             one, so it belongs to a user of that role, and the key's own routes
#                             hold it to models. Any other key of that user is an older one, and
#                             goes; without LITELLM_REGISTRATION_KEY, all do.
#   LITELLM_MANAGEMENT_KEY    a program's that keeps teams and their keys, in the same way: another
#                             user, and the routes of teams, keys, their usage and their calls.
#
# The master key, which may do everything, stays with the administrator.
import hashlib
import json
import os
import sys
import time
import urllib.error
import urllib.request

url = os.environ["LITELLM_URL"]
master = os.environ["LITELLM_MASTER_KEY"]
wait = int(os.environ["WAIT_SECONDS"])

# The keys of the platform's programs: each one's user, what LiteLLM's admin page calls it, what the key may
# call, and the path that tells whether LiteLLM takes it.
PROGRAMS = {
    "LITELLM_REGISTRATION_KEY": ("petasus-registration", "Registers models", [
        "/model/new",
        "/model/update",
        "/model/delete",
        "/model/info",
        # To try the model it has added.
        "/v1/models",
        "/v1/chat/completions",
        "/v1/embeddings",
        # To have the judge of a model group rate the questions of a test. LiteLLM asks it alone, and keeps nothing.
        "/auto_router/test_routing",
        # What the guardrails go by (petasus_guard.py), which is kept with the models.
        "/petasus/guardrails/policies",
        # Since when a model has no calls, and which one that rests was asked for (petasus_hooks.py).
        "/petasus/guardrails/calls",
        "/petasus/guardrails/status",
    ], "/v1/models"),
    # LiteLLM lets only an administrator set what a key may call, and make teams. A key of an administrator can
    # make another with more rights, so these routes keep the program to its work, and are no wall against
    # someone who has read the Secret.
    "LITELLM_MANAGEMENT_KEY": ("petasus-management", "Keeps teams and their keys", [
        "/team/new",
        "/team/update",
        "/team/delete",
        "/team/info",
        "/team/list",
        "/team/member_add",
        "/team/member_update",
        "/team/member_delete",
        "/team/daily/activity",
        # The log of calls. A key without this route reads its own calls there, and is not refused.
        "/spend/logs/v2",
        # The log of what the guardrails found, and the trial of a text.
        "/petasus/guardrails/status",
        "/petasus/guardrails/findings",
        "/petasus/guardrails/summary",
        "/petasus/guardrails/report",
        "/petasus/guardrails/test",
        "/key/generate",
        "/key/update",
        "/key/delete",
        "/key/list",
    ], "/key/list?size=1"),
}


class NotYet(Exception):
    """LiteLLM does not answer, or not as it does once it is up."""


def call(path, token, body=None):
    request = urllib.request.Request(
        url + path,
        data=None if body is None else json.dumps(body).encode(),
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            # The metrics are text.
            if response.headers.get_content_type() == "text/plain":
                return response.status, None
            return response.status, json.loads(response.read())
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")[:500]
    except (OSError, ValueError) as e:
        return 0, str(e)


def admin(path, body=None, missing=False):
    """The answer to the administrator, or None for what is not there, if it may be missing."""
    status, answer = call(path, master, body)
    if status == 200:
        return answer
    if missing and status == 404:
        return None
    raise NotYet(f"{path.partition('?')[0]}: {status} {answer}")


def digest(key):
    return hashlib.sha256(key.encode()).hexdigest()


def works(key, path="/v1/models"):
    status, answer = call(path, key)
    if status == 200:
        return True
    if status in (400, 401, 403):
        return False
    raise NotYet(f"{path}: {status} {answer}")


def info(key):
    """What LiteLLM knows of a key. By its hash, as addresses are in logs. It tells of deleted keys too."""
    have = admin("/key/info?key=" + digest(key), missing=True)
    return have["info"] if have else {"status": "deleted"}


def clients_key(key, paths):
    # Not LiteLLM's own group of the calls to models (key_type llm_api), which the keys of charts before 1.4.2
    # have: it holds more than the public address does, such as the pass-throughs, and grows with LiteLLM.
    have = info(key)
    if have["status"] == "deleted":
        # Its alias has a part of the key's hash, as an alias is for one key, and the Secret may have
        # been made again.
        admin("/key/generate", {
            "key": key,
            "allowed_routes": paths,
            "models": ["all-proxy-models"],
            "key_alias": os.environ["KEY_ALIAS"] + "-" + digest(key)[:8],
        })
        print("made the clients' key")
    elif have["allowed_routes"] != paths:
        admin("/key/update", {"key": key, "allowed_routes": paths})
        print("gave the clients' key its paths")
    if have["status"] not in ("active", "deleted"):
        # The administrator has blocked it, or let it expire.
        print("the clients' key is there, and", have["status"])
    elif "/v1/models" in paths:
        if not works(key):
            raise NotYet("LiteLLM does not take the clients' key")
        print("the clients' key works")


def metrics_key(key):
    # With the slash: without it, LiteLLM redirects.
    if works(key, "/metrics/"):
        print("the metrics' key works")
        return
    # One alias, so that the key of an earlier Secret goes.
    alias = os.environ["KEY_ALIAS"] + "-metrics"
    admin("/key/delete", {"key_aliases": [alias]}, missing=True)
    admin("/key/generate", {"key": key, "allowed_routes": ["/metrics", "/metrics/"], "key_alias": alias})
    print("made the metrics' key")
    if not works(key, "/metrics/"):
        raise NotYet("LiteLLM does not take the metrics' key it has made")


def program_key(key, user_id, alias, routes, path):
    user = admin("/user/info?user_id=" + user_id, missing=True)
    if key:
        role = {"user_id": user_id, "user_role": "proxy_admin"}
        if user is None:
            admin("/user/new", {**role, "user_alias": alias, "auto_create_key": False})
            print("made the user", user_id)
        elif user["user_info"]["user_role"] != "proxy_admin":
            admin("/user/update", role)
            print("made the user", user_id, "an administrator again")
        want = {"key": key, "user_id": user_id, "allowed_routes": routes}
        have = info(key)
        if have["status"] == "deleted":
            admin("/key/generate", {**want, "key_alias": user_id + "-" + digest(key)[:8]})
            print("made the key of", user_id)
        elif have["user_id"] != user_id or have["allowed_routes"] != routes:
            admin("/key/update", want)
            print("gave the key of", user_id, "its routes again")
        if have["status"] in ("active", "deleted"):
            if not works(key, path):
                raise NotYet(f"LiteLLM does not take the key of {user_id}")
            print("the key of", user_id, "works")
        else:
            # The administrator has blocked it, or let it expire.
            print("the key of", user_id, "is there, and", have["status"])
    elif user is None:
        return
    keys = admin(f"/key/list?user_id={user_id}&size=100")["keys"]
    older = [k for k in keys if k != (digest(key) if key else "")]
    if older:
        admin("/key/delete", {"keys": older})
        print("deleted older keys of", user_id + ":", len(older))


end = time.monotonic() + wait
while True:
    try:
        if "LITELLM_API_KEY" in os.environ:
            clients_key(os.environ["LITELLM_API_KEY"], json.loads(os.environ["LITELLM_API_PATHS"]))
        if "LITELLM_METRICS_KEY" in os.environ:
            metrics_key(os.environ["LITELLM_METRICS_KEY"])
        for name, program in PROGRAMS.items():
            program_key(os.environ.get(name), *program)
        sys.exit(0)
    except NotYet as e:
        if time.monotonic() > end:
            sys.exit(f"LiteLLM did not take the keys in {wait} seconds: {e}")
        print("waiting for LiteLLM:", e, flush=True)
    time.sleep(5)
