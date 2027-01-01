"""Downloads a model from a folder of an S3-compatible storage to the volume, once.

It is given the model's directory, --lock where several pods share the volume, and the --exclude patterns. The folder,
the storage and the key come as variables. MODEL_REVISION is the sum of the folder's list of files (revision_of), as the
console's check of the model found it: a folder that has other files now is not downloaded. Without one (main, or empty)
the files are taken as they are.

The file .downloaded says which folder and revision the directory holds, whole: with it the pod starts without the storage.
A download cut short goes on with the files that are not there yet.
"""
import fnmatch
import hashlib
import json
import os
import re
import shutil
import sys
import threading
import time
from pathlib import Path

MESSAGE = "/dev/termination-log"
# What is known of the files on the volume, and those on their way.
KEPT = ".s3"
MOST_FILES = 20000


class Stop(Exception):
    """The model cannot be downloaded, in words for the user."""


def revision_of(files):
    """Stands for all files of the folder: their names, sizes and ETags. inspect.py of kubesphere has the same."""
    digest = hashlib.sha256()
    for name in sorted(files):
        size, etag = files[name]
        digest.update(f"{json.dumps(name)} {size} {etag}\n".encode())
    return "sha256:" + digest.hexdigest()


def place_of(uri):
    found = re.fullmatch(r"s3://([^/]+)/*(.*?)/*", uri)
    if not found:
        raise Stop(f"{uri} is not s3://<bucket>/<folder>")
    bucket, folder = found.groups()
    return bucket, folder + "/" if folder else ""


class Storage:
    def __init__(self, uri, endpoint="", region="", key="", secret=""):
        self.uri, (self.bucket, self.prefix) = uri, place_of(uri)
        self.endpoint, self.key, self.secret = endpoint, key, secret
        self.connect(region or "us-east-1")

    def connect(self, region):
        import boto3
        from botocore import UNSIGNED
        from botocore.config import Config

        self.region = region
        self.client = boto3.session.Session().client(
            "s3", endpoint_url=self.endpoint or None, region_name=region, aws_access_key_id=self.key or None,
            aws_secret_access_key=self.secret or None,
            config=Config(connect_timeout=10, read_timeout=60, retries={"mode": "standard", "total_max_attempts": 6}, max_pool_connections=32,
                          # Other storages know neither the bucket's own host name nor the newer checksums.
                          s3={"addressing_style": "path"} if self.endpoint else {}, request_checksum_calculation="when_required",
                          response_checksum_validation="when_required", **({} if self.key else {"signature_version": UNSIGNED})))

    def list(self):
        """The files of the folder: a name within it, with the size and the ETag."""
        from botocore.exceptions import ClientError

        try:
            return self.listed()
        except ClientError as e:
            # A storage may say which region it goes by.
            region = e.response.get("Error", {}).get("Region")
            if e.response.get("Error", {}).get("Code") != "AuthorizationHeaderMalformed" or not region or region == self.region:
                raise
            self.connect(region)
            return self.listed()

    def listed(self):
        files = {}
        for page in self.client.get_paginator("list_objects_v2").paginate(Bucket=self.bucket, Prefix=self.prefix):
            for found in page.get("Contents", []):
                name = found["Key"][len(self.prefix):]
                # A folder made by hand is an empty object with a / at its end.
                if not name or name.endswith("/"):
                    continue
                if any(part in ("", ".", "..") for part in name.split("/")) or "\\" in name or "\0" in name:
                    raise Stop(f"the folder has a file whose name leads out of it: {name!r}")
                files[name] = (int(found["Size"]), found.get("ETag", "").strip('"'))
                if len(files) > MOST_FILES:
                    raise Stop(f"{self.uri} has more than {MOST_FILES} files: it is no folder of one model")
        return files


def kept_of(path):
    try:
        found = json.loads(path.read_text())
        return {name: (int(size), str(etag)) for name, (size, etag) in found.items()}
    except (OSError, ValueError, TypeError, AttributeError):
        return {}


class Progress:
    """Says every few seconds how much is there, as download-progress.py does for Hugging Face."""

    def __init__(self, here, total):
        self.here, self.total, self.said, self.lock = here, total, 0.0, threading.Lock()
        self.say()

    def say(self):
        print(f"downloaded {min(self.here, self.total)} of {self.total} bytes", flush=True)
        self.said = time.monotonic()

    def add(self, count):
        with self.lock:
            self.here += count
            if time.monotonic() - self.said > 3:
                self.say()


def download(storage, directory, files):
    from boto3.s3.transfer import TransferConfig

    kept, record = directory / KEPT, directory / KEPT / "files.json"
    kept.mkdir(parents=True, exist_ok=True)
    there = kept_of(record)
    for name in [name for name in there if name not in files]:
        # Of another revision: vLLM would read its weights too.
        (directory / name).unlink(missing_ok=True)
        del there[name]
    whole = {n for n in files if there.get(n) == files[n] and (directory / n).is_file() and (directory / n).stat().st_size == files[n][0]}
    total = sum(size for size, _ in files.values())
    need, free = total - sum(files[n][0] for n in whole), shutil.disk_usage(directory).free
    need -= sum((directory / n).stat().st_size for n in files if n not in whole and (directory / n).is_file())
    if need > free:
        raise Stop(f"the volume is too small: the model needs {need / 1e9:.1f} GB more, and {free / 1e9:.1f} GB are free")
    progress = Progress(sum(files[n][0] for n in whole), total)
    for name in sorted(files):
        if name in whole:
            continue
        size, etag = files[name]
        target, part = directory / name, kept / "part"
        target.parent.mkdir(parents=True, exist_ok=True)
        # The old file makes room for the new one.
        target.unlink(missing_ok=True)
        storage.client.download_file(storage.bucket, storage.prefix + name, str(part), Callback=progress.add,
                                     Config=TransferConfig(multipart_threshold=64 << 20, multipart_chunksize=64 << 20, max_concurrency=8))
        if part.stat().st_size != size:
            raise Stop(f"{name} changed while it was downloaded")
        part.rename(target)
        there[name] = (size, etag)
        fresh = kept / "files.json.new"
        fresh.write_text(json.dumps(there))
        fresh.rename(record)
    progress.say()


def main(directory, options):
    env = os.environ.get
    uri, revision = env("MODEL_S3_URI", ""), env("MODEL_REVISION", "")
    want, done = f"{uri}@{revision}", directory / ".downloaded"
    directory.mkdir(parents=True, exist_ok=True)
    if "--lock" in options:
        import fcntl

        # One pod downloads, and the others wait. The lock goes with the process that has it.
        lock = open(f"{directory}.lock", "a")
        try:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError:
                print(f"waiting for the pod that downloads {want}", flush=True)
                fcntl.flock(lock, fcntl.LOCK_EX)
        except OSError:
            print("the volume has no locks: going on without", flush=True)
    if done.is_file() and done.read_text().strip() == want:
        print(f"{want} is on the volume")
        return
    done.unlink(missing_ok=True)
    storage = Storage(uri, env("MODEL_S3_ENDPOINT", ""), env("MODEL_S3_REGION", ""), env("AWS_ACCESS_KEY_ID", ""), env("AWS_SECRET_ACCESS_KEY", ""))
    exclude = [o[len("--exclude="):] for o in options if o.startswith("--exclude=")]

    def now():
        files = storage.list()
        if not files:
            raise Stop(f"{uri} has no files")
        if revision.startswith("sha256:") and revision_of(files) != revision:
            raise Stop(f"the files of {uri} are not those that were checked: they have changed since. Import the model again")
        return files

    files = now()
    # What another volume's download left there, if the folder was copied from one, is no part of the model.
    exclude += [KEPT + "/*", ".downloaded", ".cache/*"]
    download(storage, directory, {n: f for n, f in files.items() if not any(fnmatch.fnmatch(n, p) for p in exclude)})
    # A file may have changed meanwhile.
    if now() != files:
        raise Stop(f"the files of {uri} changed while they were downloaded")
    done.write_text(want + "\n")


def words(e):
    """What went wrong, for the user. The key is in none of it."""
    from botocore.exceptions import BotoCoreError, ClientError

    uri, host = os.environ.get("MODEL_S3_URI", ""), os.environ.get("MODEL_S3_ENDPOINT") or "AWS S3"
    if isinstance(e, Stop):
        return str(e)
    if isinstance(e, ClientError):
        code = str(e.response.get("Error", {}).get("Code", ""))
        status = e.response.get("ResponseMetadata", {}).get("HTTPStatusCode")
        if code == "NoSuchBucket":
            return f"{host} has no bucket of {uri}"
        if status in (401, 403) or code in ("AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch"):
            return f"{host} refuses {uri}: " + ("the access key may not read it" if os.environ.get("AWS_ACCESS_KEY_ID") else "it needs an access key")
        return f"{host} answered {code or status} for {uri}"
    if isinstance(e, BotoCoreError):
        return f"{host} cannot be reached: {type(e).__name__}"
    return f"the download of {uri} failed: {type(e).__name__}: {e}"


if __name__ == "__main__":
    try:
        main(Path(sys.argv[1]), sys.argv[2:])
    except Exception as e:
        text = words(e)
        print(text, file=sys.stderr, flush=True)
        try:
            with open(MESSAGE, "w", encoding="utf-8") as f:
                f.write(text[:4000])
        except OSError:
            pass
        sys.exit(1)
