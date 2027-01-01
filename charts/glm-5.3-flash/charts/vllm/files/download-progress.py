"""Says every few seconds how much of the model is on the volume, for the console to show:

    downloaded 19327352832 of 33145678901 bytes

It is given the model's directory and the --exclude arguments of the download beside it, and ends with it.
What Hugging Face's library keeps in .cache/huggingface tells the files of this commit from those of another. The library
holds much of a large file in memory before it writes it, so what the pod has received counts too: nothing else in it
is on the network meanwhile. It is no part of the download: where it cannot tell, it says nothing.
"""
import os
import sys
import time
from pathlib import Path


def wanted(excludes):
    from huggingface_hub import HfApi
    from huggingface_hub.utils import filter_repo_objects

    info = HfApi().model_info(os.environ["MODEL_ID"], revision=os.environ["MODEL_REVISION"], files_metadata=True)
    files = filter_repo_objects(info.siblings, ignore_patterns=excludes, key=lambda f: f.rfilename)
    return {f.rfilename: (f.lfs.sha256 if f.lfs else f.blob_id, f.size or 0) for f in files}


def received():
    """The bytes that came over the pod's network cards."""
    try:
        with open("/proc/net/dev") as f:
            cards = [line.split(":", 1) for line in f if ":" in line]
        return sum(int(numbers.split()[0]) for name, numbers in cards if name.strip() != "lo")
    except (OSError, ValueError, IndexError):
        return 0


def on_disk(path):
    """A file may be written from several places at once: what is not there yet takes no blocks."""
    try:
        s = path.stat()
    except OSError:
        return 0
    # Some volumes count no blocks at all.
    return min(s.st_size, s.st_blocks * 512) if s.st_blocks else s.st_size


def downloaded(dir, files):
    """What is there of the files, and what is there of those that are whole."""
    cache = dir / ".cache" / "huggingface" / "download"
    etags = {etag for etag, _ in files.values()}
    unfinished = {}
    for path in cache.rglob("*.incomplete"):
        for etag in etags.intersection(path.name.split(".")):
            unfinished[etag] = max(unfinished.get(etag, 0), on_disk(path))
    here, whole = 0, 0
    for name, (etag, size) in files.items():
        try:
            there = (cache / (name + ".metadata")).read_text().split("\n")[1] == etag and (dir / name).exists()
        except (OSError, IndexError):
            there = False
        here += size if there else min(size, unfinished.get(etag, 0))
        whole += size if there else 0
    return here, whole


def main(dir, excludes):
    parent = os.getppid()
    files = wanted(excludes)
    total = sum(size for _, size in files.values())
    before, start = received(), downloaded(Path(dir), files)[1]
    last = -1
    while total and os.getppid() == parent:
        now = min(total, max(last, downloaded(Path(dir), files)[0], start + received() - before))
        if now != last:
            print(f"downloaded {now} of {total} bytes", flush=True)
        last = now
        time.sleep(3)


if __name__ == "__main__":
    try:
        main(sys.argv[1], [a[len("--exclude="):] for a in sys.argv[2:] if a.startswith("--exclude=")])
    except Exception as e:
        print(f"how far the download is cannot be told: {type(e).__name__}", flush=True)
