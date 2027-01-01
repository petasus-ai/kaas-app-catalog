# How fast this node writes to the volume and reads from it, past the memory of the node. LMCache's servers measure
# all at once, as they would load caches all at once, and in the pod and by the path that the cache has.
import mmap
import os
import threading
import time

BLOCK = 16 * 1024 * 1024
# The small reads, of which the slowest in a hundred counts: one after the other, as a request waits for its first.
SMALL = 4096
SMALL_READS = 500


def mount_of(path, table="/proc/self/mounts"):
    """The file system that a path is on and how it is connected, from what the kernel says."""
    path, best = os.path.realpath(path), None
    with open(table) as mounts:
        for line in mounts:
            source, target, kind, options = line.split()[:4]
            target = target.encode().decode("unicode_escape")
            if (path + "/").startswith(target.rstrip("/") + "/") and (best is None or len(target) >= len(best[1])):
                best = source, target, kind, options.split(",")
    if best is None:
        return {"fileSystem": "", "transport": ""}
    source, _, kind, options = best
    transport = ""
    if kind.startswith("nfs"):
        transport = next((o.removeprefix("proto=") for o in options if o.startswith("proto=")), "")
    elif kind == "lustre":
        # Lustre names its network in the address: 10.0.0.1@o2ib:/share.
        network = source.split(":")[0].partition("@")[2].rstrip("0123456789")
        transport = {"o2ib": "rdma", "tcp": "tcp", "kfi": "rdma", "gni": "rdma"}.get(network, network)
    return {"fileSystem": kind, "transport": transport.removesuffix("6")}


def _open(path, flags):
    """Opens a file past the page cache; where the file system does not take that, says so."""
    try:
        return os.open(path, flags | os.O_DIRECT, 0o600), True
    except (OSError, AttributeError):
        return os.open(path, flags, 0o600), False


def _run(threads, work):
    errors = []

    def one(i):
        try:
            work(i)
        except OSError as error:
            errors.append(error.strerror or type(error).__name__)

    started = time.monotonic()
    running = [threading.Thread(target=one, args=(i,)) for i in range(threads)]
    for thread in running:
        thread.start()
    for thread in running:
        thread.join()
    if errors:
        raise RuntimeError(errors[0])
    return time.monotonic() - started


def measure(directory, node, step, size, threads):
    """One step of the test: write, read or clean. Gives bytes per second."""
    per_thread = max(1, size // threads // BLOCK)
    names = [os.path.join(directory, f"petasus-speed-{node}-{i}.bin") for i in range(threads)]
    if step == "clean":
        for name in names:
            try:
                os.unlink(name)
            except FileNotFoundError:
                pass
        return {}
    direct = []

    def write(i):
        # Memory of its own, at a page's border as O_DIRECT wants it. Not zeros, which a storage may not write.
        with mmap.mmap(-1, BLOCK) as buffer:
            buffer.write(os.urandom(BLOCK))
            fd, past = _open(names[i], os.O_WRONLY | os.O_CREAT | os.O_TRUNC)
            direct.append(past)
            try:
                for n in range(per_thread):
                    buffer[0:8] = n.to_bytes(8, "little")
                    if os.write(fd, buffer) != BLOCK:
                        raise OSError(0, "the volume is full")
                os.fsync(fd)
            finally:
                os.close(fd)

    def read(i):
        with mmap.mmap(-1, BLOCK) as buffer:
            fd, past = _open(names[i], os.O_RDONLY)
            direct.append(past)
            try:
                if not past:
                    os.posix_fadvise(fd, 0, 0, os.POSIX_FADV_DONTNEED)
                for _ in range(per_thread):
                    if os.readv(fd, [buffer]) != BLOCK:
                        raise OSError(0, "a file of the test is not whole")
            finally:
                os.close(fd)

    def latency():
        times = []
        with mmap.mmap(-1, SMALL) as buffer:
            fd, past = _open(names[0], os.O_RDONLY)
            if not past:
                os.close(fd)
                return {}  # the page cache would answer, and not the volume
            try:
                for n in range(SMALL_READS):
                    at = (n * 7919) % (per_thread * BLOCK // SMALL) * SMALL
                    started = time.monotonic()
                    if os.preadv(fd, [buffer], at) != SMALL:
                        raise OSError(0, "a file of the test is not whole")
                    times.append(time.monotonic() - started)
            finally:
                os.close(fd)
        return {"p99Seconds": sorted(times)[int(len(times) * 0.99) - 1]}

    seconds = _run(threads, write if step == "write" else read)
    result = {"bytesPerSecond": int(per_thread * threads * BLOCK / max(seconds, 1e-6)), "direct": all(direct)}
    return {**result, **latency()} if step == "read" else result
