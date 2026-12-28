# Makes the clients' key in LiteLLM, with the value the Secret has. The key may call the models
# and nothing else; the master key, which may do everything, stays with the administrator. A key
# that works already is left as it is, so this can run again after every upgrade.
import hashlib
import json
import os
import sys
import time
import urllib.error
import urllib.request

url = os.environ["LITELLM_URL"]
master = os.environ["LITELLM_MASTER_KEY"]
key = os.environ["LITELLM_API_KEY"]


def call(path, token, body=None):
    request = urllib.request.Request(
        url + path,
        data=None if body is None else json.dumps(body).encode(),
        headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return response.status, ""
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")[:500]
    except OSError as e:
        return 0, str(e)


end = time.monotonic() + 1800
while time.monotonic() < end:
    status, message = call("/v1/models", key)
    if status == 200:
        print("the key works")
        sys.exit(0)
    if status in (400, 401, 403):
        # LiteLLM answers and does not know the key. Its alias has a part of the key's hash, as an
        # alias is for one key, and the Secret may have been made again.
        status, message = call("/key/generate", master, {
            "key": key,
            "key_type": "llm_api",
            "models": ["all-proxy-models"],
            "key_alias": os.environ["KEY_ALIAS"] + "-" + hashlib.sha256(key.encode()).hexdigest()[:8],
        })
        if status == 200:
            print("made the key")
            continue
    print("waiting for LiteLLM:", status, message, flush=True)
    time.sleep(5)
sys.exit("LiteLLM did not take the key in 30 minutes")
