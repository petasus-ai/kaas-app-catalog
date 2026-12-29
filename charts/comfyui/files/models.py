"""Downloads the models of /config/models.json that the volume lacks. One cut short goes on where it stopped."""
import json
import os
import pathlib
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = pathlib.Path("/data/models")
TOKEN = os.environ.get("HF_TOKEN", "")


class NoTokenElsewhere(urllib.request.HTTPRedirectHandler):
    """Hugging Face sends a download on to its storage, which must not get the token."""

    def redirect_request(self, req, fp, code, msg, headers, newurl):
        new = super().redirect_request(req, fp, code, msg, headers, newurl)
        if new and urllib.parse.urlsplit(newurl).hostname != "huggingface.co":
            new.remove_header("Authorization")
        return new


def fetch(url, part):
    have = part.stat().st_size if part.exists() else 0
    req = urllib.request.Request(url, headers={"User-Agent": "kaas-app-catalog"})
    if TOKEN and urllib.parse.urlsplit(url)[:2] == ("https", "huggingface.co"):
        req.add_header("Authorization", "Bearer " + TOKEN)
    if have:
        req.add_header("Range", f"bytes={have}-")
    try:
        r = opener.open(req, timeout=60)
    except urllib.error.HTTPError as e:
        # Nothing is left to fetch: the part is whole.
        if e.code == 416 and have:
            return
        raise
    with r, open(part, "ab" if r.status == 206 else "wb") as f:
        want = f.tell() + int(r.headers.get("Content-Length") or 0)
        while chunk := r.read(1 << 22):
            f.write(chunk)
        if r.headers.get("Content-Length") and f.tell() != want:
            raise OSError(f"the download ended at {f.tell()} of {want} bytes")


opener = urllib.request.build_opener(NoTokenElsewhere)
for model in json.loads(pathlib.Path("/config/models.json").read_text()):
    dest = ROOT / model["path"]
    if ROOT not in pathlib.Path(os.path.normpath(dest)).parents:
        sys.exit(f"{model['path']} is outside models/")
    if dest.exists():
        print(model["path"], "is on the volume", flush=True)
        continue
    dest.parent.mkdir(parents=True, exist_ok=True)
    part = dest.with_name(dest.name + ".part")
    print("downloading", model["path"], "from", model["url"], flush=True)
    for attempt in range(5):
        try:
            fetch(model["url"], part)
            break
        except OSError as e:
            if attempt == 4 or (isinstance(e, urllib.error.HTTPError) and e.code < 500):
                sys.exit(f"{model['url']}: {e}")
            print(f"{e}: again", flush=True)
            time.sleep(5)
    part.rename(dest)
