# The start of vLLM with the LMCache server of its node (kvOffload.storage).
#
# A model has to answer without its cache too, but LMCache's connector keeps vLLM from starting when the server is
# not there, and when the server refuses the model's KV cache. So vLLM starts without the connector then. Called
# with the arguments of vllm serve.
import json
import os
import subprocess
import sys
import time

FLAG = "--kv-transfer-config="
# It is there from the start of vLLM until the server has the model's KV cache (petasus_lmcache.py). Found at a
# start, it says that the last one failed in between. The directory lasts as long as the pod.
MARK = os.path.join(os.environ.get("HOME", "/tmp"), ".petasus-lmcache-starting")
# The server may start with the node, as this pod does.
WAIT = float(os.environ.get("PETASUS_LMCACHE_WAIT", "180"))

# Asks for something that needs the key. LMCache's client has threads of its own, so it gets a process.
PING = """
import sys
from lmcache.integration.vllm.vllm_multi_process_adapter import get_lmcache_chunk_size
from lmcache.v1.client.transport.factory import RequestClientFactory
client = RequestClientFactory.create(sys.argv[1])
get_lmcache_chunk_size(client, timeout=10)
"""


def clear():
    try:
        os.unlink(MARK)
    except FileNotFoundError:
        pass


def answers(url):
    until = time.monotonic() + WAIT
    while True:
        try:
            if subprocess.run([sys.executable, "-P", "-c", PING, url], timeout=60, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0:
                return True
        except subprocess.TimeoutExpired:
            pass
        if time.monotonic() > until:
            return False
        time.sleep(3)


def arguments(args):
    """The arguments that vLLM gets, and why the connector is not among them."""
    ours = [a for a in args if a.startswith(FLAG)]
    if not ours:
        return args, ""
    extra = json.loads(ours[-1].removeprefix(FLAG))["kv_connector_extra_config"]
    why = ""
    if os.path.exists(MARK):
        why = "at the last start its server did not take the KV cache of this model"
    elif not os.environ.get("LMCACHE_API_KEY"):
        why = "this project has no key for it"
    elif not answers(f"{extra['lmcache.mp.host']}:{extra['lmcache.mp.port']}"):
        why = f"its server has not answered for {WAIT:.0f} seconds"
    return ([a for a in args if not a.startswith(FLAG)] if why else args), why


def main():
    args, why = arguments(sys.argv[1:])
    if why:
        print(f"WARNING petasus_lmcache: this model starts without the AI storage: {why}. Start it again to try again.", file=sys.stderr, flush=True)
        clear()
    elif any(a.startswith(FLAG) for a in args):
        open(MARK, "w").close()
    os.execvp("vllm", ["vllm", "serve", *args])


if __name__ == "__main__":
    main()
