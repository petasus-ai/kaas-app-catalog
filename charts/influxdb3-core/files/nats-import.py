"""Takes messages from a stream of NATS JetStream and writes them into InfluxDB 3. Python's standard library alone.

A message is confirmed to NATS after InfluxDB has stored it, so what comes while InfluxDB is away waits in the
stream. One that comes twice is the same row, as its time is the one NATS gave it, or the message's own.
"""
import datetime
import json
import os
import re
import select
import signal
import socket
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

E = os.environ
SUBJECT = E["SUBJECT"].split(".")  # such as sensors.{site}.{device}
FILTER = ".".join("*" if p.startswith("{") else p for p in SUBJECT)
TABLE, DATABASE, STREAM = E["TABLE"], E["DATABASE"], E["STREAM"]
INFLUX, TOKEN = E["INFLUX_URL"], E["INFLUX_TOKEN"]
MAX_AGE = int(E["MAX_AGE_HOURS"]) * 3600 * 10**9
MAX_BYTES = int(E["MAX_BYTES"])
BATCH = 5000
READY = "/tmp/ready"


def log(*a):
    print(datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"), *a, flush=True)


class Nats:
    """The few words of NATS's protocol that a reader of a stream needs."""

    def __init__(self):
        self.sock = socket.create_connection((E["NATS_HOST"], int(E["NATS_PORT"])), timeout=30)
        self.buffer = b""
        self.next = 0
        self.line()  # INFO
        hello = {"verbose": False, "pedantic": False, "headers": True, "no_responders": True, "lang": "python",
                 "version": "1", "name": "influxdb-import", "user": E["NATS_USER"], "pass": E["NATS_PASSWORD"]}
        self.send(b"CONNECT " + json.dumps(hello).encode() + b"\r\nPING\r\n")
        while (line := self.line()) != b"PONG":
            pass
        self.inbox = "_INBOX." + os.urandom(12).hex()
        self.send(f"SUB {self.inbox}.> 1\r\n".encode())

    def send(self, data):
        self.sock.sendall(data)

    def read(self, end):
        """What has come, up to where end finds the end of it."""
        while (n := end(self.buffer)) < 0:
            more = self.sock.recv(1 << 18)
            if not more:
                raise ConnectionError("NATS closed the connection")
            self.buffer += more
        data, self.buffer = self.buffer[:n], self.buffer[n + 2:]
        return data

    def quiet(self, seconds):
        """Whether nothing comes for that long."""
        return not self.buffer and not select.select([self.sock], [], [], max(0, seconds))[0]

    def line(self):
        line = self.read(lambda b: b.find(b"\r\n"))
        if line == b"PING":
            self.send(b"PONG\r\n")
        elif line.startswith(b"-ERR"):
            raise ConnectionError("NATS says " + line[5:].decode())
        return line

    def publish(self, subject, data=b"", reply=""):
        self.send(f"PUB {subject} {reply} {len(data)}\r\n".encode() + data + b"\r\n")

    def message(self):
        """The next message: its subject, its address for an answer, its status and its data."""
        while True:
            line = self.line()
            if line.startswith((b"MSG ", b"HMSG ")):
                break
        word, subject, _, *rest = line.decode().split(" ")
        total = int(rest.pop())
        head = int(rest.pop()) if word == "HMSG" else 0
        data = self.read(lambda b: total if len(b) >= total + 2 else -1)
        status = data[:head].split(b"\r\n")[0].split(b" ", 1)
        return subject, rest[0] if rest else "", status[1].decode() if len(status) > 1 else "", data[head:]

    def ask(self, subject, body=None):
        """One request to JetStream's API, with its answer."""
        self.next += 1
        inbox = f"{self.inbox}.api{self.next}"
        self.publish("$JS.API." + subject, json.dumps(body).encode() if body else b"", inbox)
        while True:
            to, _, status, data = self.message()
            if to == inbox:
                if status:
                    raise ConnectionError("JetStream does not answer: " + status)
                return json.loads(data)


def influx(path, body, method="POST"):
    kind, data = ("text/plain", body) if isinstance(body, bytes) else ("application/json", json.dumps(body).encode())
    head = {"Authorization": "Bearer " + TOKEN, "Content-Type": kind}
    request = urllib.request.Request(INFLUX + path, data, head, method=method)
    with urllib.request.urlopen(request, timeout=60) as answer:
        return answer.read()


def prepare(nats):
    """The database, the stream and the reader of it, unless they are there."""
    keep = {"db": DATABASE, "retention_period": E["RETENTION"]} if E["RETENTION"] else {"db": DATABASE}
    tags = [p[1:-1] for p in SUBJECT if p.startswith("{")]
    for path, body in ("database", keep), ("table", {"db": DATABASE, "table": TABLE, "tags": tags, "fields": []}):
        try:
            influx("/api/v3/configure/" + path, body)
            log("made the", path, body.get("table", DATABASE))
        except urllib.error.HTTPError as e:
            if e.code != 409:
                raise RuntimeError(f"InfluxDB refuses the {path}: {e.code} {e.read()[:300]}")
    if E["RETENTION"]:
        influx("/api/v3/configure/database", keep, "PUT")

    want = {"name": STREAM, "subjects": [FILTER], "retention": "limits", "storage": "file", "discard": "old",
            "max_age": MAX_AGE, "max_bytes": MAX_BYTES, "num_replicas": int(E["STREAM_REPLICAS"])}
    there = nats.ask("STREAM.INFO." + STREAM)
    if "error" in there:
        answer = nats.ask("STREAM.CREATE." + STREAM, want)
    elif any(there["config"].get(k) != v for k, v in want.items()):
        answer = nats.ask("STREAM.UPDATE." + STREAM, {**there["config"], **want})
    else:
        answer = {}
    if "error" in answer:
        raise RuntimeError("JetStream refuses the stream: " + answer["error"]["description"])
    answer = nats.ask(f"CONSUMER.DURABLE.CREATE.{STREAM}.influxdb", {"stream_name": STREAM, "config": {
        "durable_name": "influxdb", "ack_policy": "explicit", "deliver_policy": "all", "ack_wait": 120 * 10**9,
        "max_ack_pending": 10 * BATCH}})
    if "error" in answer:
        raise RuntimeError("JetStream refuses the consumer: " + answer["error"]["description"])


def fields(value, name=""):
    """The columns of a message: a number is always a float, an object in an object gets a longer name."""
    if isinstance(value, dict):
        for k, v in value.items():
            yield from fields(v, f"{name}_{k}" if name else str(k))
    elif isinstance(value, bool):
        yield name or "value", "true" if value else "false"
    elif isinstance(value, (int, float)):
        if value == value and abs(value) != float("inf"):
            yield name or "value", repr(float(value))
    elif value is not None:
        text = value if isinstance(value, str) else json.dumps(value)
        yield name or "value", '"' + text.replace("\\", "\\\\").replace('"', '\\"') + '"'


def own_time(t):
    """A message's own time in nanoseconds: ISO 8601, or a number since 1970 in s, ms, us or ns."""
    if isinstance(t, str):
        t = datetime.datetime.fromisoformat(t)
        t = (t if t.tzinfo else t.replace(tzinfo=datetime.timezone.utc)).timestamp()
    digits = len(str(int(t)))
    return int(t * 10 ** (9 if digits <= 11 else 6 if digits <= 14 else 3 if digits <= 17 else 0))


def arrival(reply):
    """When NATS got the message, which is a part of the address for its confirmation."""
    parts = reply.split(".")
    return int(parts[7 if len(parts) == 9 else 9])


def key(text):
    return re.sub(r"([,= \\])", r"\\\1", re.sub(r"[\r\n]", " ", text))


def row(subject, arrived, data):
    """One line of InfluxDB's line protocol."""
    value = json.loads(data)
    when = arrived
    if isinstance(value, dict) and "time" in value:
        when = own_time(value.pop("time"))
    columns = ",".join(f"{key(k)}={v}" for k, v in fields(value) if k)
    if not columns:
        raise ValueError("no values in it")
    tags = "".join(f",{key(name[1:-1])}={key(part)}" for name, part in zip(SUBJECT, subject.split("."))
                   if name.startswith("{"))
    return f"{key(TABLE)}{tags} {columns} {when}"


def store(rows):
    """Writes until InfluxDB has it. What InfluxDB refuses for good, such as text in a column of numbers, goes to the log."""
    query = urllib.parse.urlencode({"db": DATABASE, "precision": "nanosecond", "accept_partial": "true"})
    wait = 1
    while True:
        try:
            influx("/api/v3/write_lp?" + query, "\n".join(rows).encode())
            return
        except urllib.error.HTTPError as e:
            text = e.read()[:1000].decode(errors="replace")
            if e.code in (400, 422):
                log("InfluxDB refuses rows:", text)
                return
            log("InfluxDB answers", e.code, text)
        except OSError as e:
            log("InfluxDB is away:", e)
        if os.path.exists(READY):
            os.remove(READY)
        time.sleep(wait)
        wait = min(wait * 2, 15)


def run():
    nats = Nats()
    prepare(nats)
    open(READY, "w").close()
    log("writes", FILTER, "to the table", TABLE, "of the database", DATABASE)
    asked, count, bad = 0, 0, 0
    while True:
        # NATS answers with up to BATCH messages, and ends the request with a status after five seconds.
        asked += 1
        nats.publish(f"$JS.API.CONSUMER.MSG.NEXT.{STREAM}.influxdb",
                     json.dumps({"batch": BATCH, "expires": 5 * 10**9}).encode(), f"{nats.inbox}.get{asked}")
        left = BATCH
        while left:
            rows, acks, first = [], [], None
            # A second's messages go in one write.
            while left and (first is None or not nats.quiet(first + 1 - time.monotonic()) and time.monotonic() - first < 1):
                subject, reply, status, data = nats.message()
                if status and not reply.startswith("$JS.ACK."):
                    if not status.startswith(("404", "408")):
                        raise ConnectionError("JetStream says " + status)
                    left = 0
                    break
                left -= 1
                first = first or time.monotonic()
                acks.append(reply)
                try:
                    rows.append(row(subject, arrival(reply), data))
                except (ValueError, TypeError, OverflowError) as e:
                    bad += 1
                    log(f"leaves out a message of {subject}, the {bad}. so far: {e}: {data[:200]!r}")
            if rows:
                store(rows)
                open(READY, "w").close()
                if count // 100000 != (count + len(rows)) // 100000:
                    log(count + len(rows), "messages written since the start")
                count += len(rows)
            for reply in acks:
                nats.publish(reply, b"+ACK")


if __name__ == "__main__":
    # As the first process of its container it would not stop at a signal by itself.
    signal.signal(signal.SIGTERM, lambda *a: sys.exit(0))
    wait = 1
    while True:
        started = time.monotonic()
        try:
            run()
        except (OSError, RuntimeError, ValueError, KeyError) as e:
            log(type(e).__name__ + ":", e)
        if os.path.exists(READY):
            os.remove(READY)
        wait = 1 if time.monotonic() - started > 60 else min(wait * 2, 15)
        time.sleep(wait)
