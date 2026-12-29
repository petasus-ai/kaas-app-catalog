# Before the API starts: waits for the databases, brings Onyx's tables up to date and, at the first start,
# makes the administrator, closes the registration and enters the language models. Onyx gives the first who
# registers all rights, so this is done with a server that answers in this container alone.
import json
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

import psycopg2

API = "http://127.0.0.1:8080"


def say(text):
    print("setup: " + text, flush=True)


def wait_for(address):
    host, port = address.rsplit(":", 1)
    for attempt in range(180):
        try:
            socket.create_connection((host, int(port)), 5).close()
            return
        except OSError:
            if attempt % 6 == 0:
                say("waiting for " + address)
            time.sleep(5)
    sys.exit("setup: " + address + " does not answer")


def call(method, path, body=None, cookie="", form=False, base=API, key=""):
    headers = {"Content-Type": "application/json"}
    data = None
    if form:
        headers["Content-Type"] = "application/x-www-form-urlencoded"
        data = urllib.parse.urlencode(body).encode()
    elif body is not None:
        data = json.dumps(body).encode()
    if cookie:
        headers["Cookie"] = cookie
    if key:
        headers["Authorization"] = "Bearer " + key
    request = urllib.request.Request(base + path, data=data, headers=headers, method=method)
    with urllib.request.urlopen(request, timeout=60) as answer:
        cookies = [c.split(";", 1)[0] for c in answer.headers.get_all("Set-Cookie") or []]
        text = answer.read().decode()
        return (json.loads(text) if text else None), "; ".join(cookies)


def database():
    return psycopg2.connect(
        host=os.environ["POSTGRES_HOST"],
        port=os.environ["POSTGRES_PORT"],
        dbname=os.environ["POSTGRES_DB"],
        user=os.environ["POSTGRES_USER"],
        password=os.environ["POSTGRES_PASSWORD"],
    )


def is_set_up():
    # A table of our own, beside Onyx's: what was done once is the administrator's to change later.
    with database() as connection, connection.cursor() as cursor:
        cursor.execute("CREATE TABLE IF NOT EXISTS catalog_setup (done_at timestamptz NOT NULL DEFAULT now())")
        cursor.execute("SELECT count(*) FROM catalog_setup")
        return cursor.fetchone()[0] > 0


def enter_models(cookie):
    base = os.environ.get("MODELS_URL", "").rstrip("/")
    if not base:
        return
    key = os.environ.get("MODELS_KEY", "")
    names = json.loads(os.environ.get("MODELS_NAMES") or "[]")
    if not names:
        try:
            names = [m["id"] for m in call("GET", "/models", base=base, key=key)[0]["data"]]
        except (OSError, ValueError, KeyError, TypeError) as error:
            say(f"{base} gave no list of models ({error}): enter it in the page, or name them in openai.models")
            return
    if not names:
        say(f"{base} has no models: enter it in the page")
        return
    provider = {
        "name": "Models",
        "provider": "openai_compatible",
        "api_base": base,
        "api_key": key or None,
        "api_key_changed": True,
        "model_configurations": [{"name": n, "is_visible": True, "supports_chat": True} for n in names],
        "chat_default_candidate": names[0],
    }
    try:
        call("PUT", "/admin/llm/provider?is_creation=true", provider, cookie)
        say("entered the models " + ", ".join(names))
    except urllib.error.HTTPError as error:
        say(f"Onyx did not take the models ({error.code} {error.read().decode()[:300]}): enter them in the page")


def first_start():
    server = subprocess.Popen(["uvicorn", "onyx.main:app", "--host", "127.0.0.1", "--port", "8080"])
    try:
        for _ in range(240):
            if server.poll() is not None:
                sys.exit("setup: the API ended")
            try:
                call("GET", "/health")
                break
            except OSError:
                time.sleep(3)
        else:
            sys.exit("setup: the API does not answer")
        email, password = os.environ["ADMIN_EMAIL"], os.environ["ADMIN_PASSWORD"]
        try:
            call("POST", "/auth/register", {"email": email, "username": email, "password": password})
            say("made the administrator " + email)
        except urllib.error.HTTPError as error:
            # A start before this one may have come this far; then the sign-in below works.
            say(f"{email} was not made: {error.code} {error.read().decode()[:300]}")
        _, cookie = call("POST", "/auth/login", {"username": email, "password": password}, form=True)
        if os.environ["REGISTRATION"] != "true":
            call("PATCH", "/admin/settings", {"invite_only_enabled": True}, cookie)
            say("closed the registration")
        enter_models(cookie)
    finally:
        server.terminate()
        server.wait()
    with database() as connection, connection.cursor() as cursor:
        cursor.execute("INSERT INTO catalog_setup DEFAULT VALUES")


for address in os.environ["WAIT_FOR"].split():
    wait_for(address)
subprocess.run(["alembic", "upgrade", "head"], check=True)
if is_set_up():
    say("done before")
else:
    first_start()
