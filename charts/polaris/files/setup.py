# Makes the catalogs of the chart's values in Polaris, each with a user for the engines whose
# credentials the chart has put in a Secret. What is there already stays as it is, so this can run
# again after every upgrade.
import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

url = os.environ["POLARIS_URL"]


def call(method, path, token=None, body=None, form=None):
    headers = {"Accept": "application/json"}
    data = None
    if token:
        headers["Authorization"] = "Bearer " + token
    if form is not None:
        data = urllib.parse.urlencode(form).encode()
    elif body is not None:
        data = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(url + path, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            text = response.read()
            return response.status, json.loads(text) if text else {}
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors="replace")[:500]
    except OSError as e:
        return 0, str(e)


def login(client_id, client_secret):
    status, answer = call("POST", "/api/catalog/v1/oauth/tokens", form={
        "grant_type": "client_credentials",
        "client_id": client_id,
        "client_secret": client_secret,
        "scope": "PRINCIPAL_ROLE:ALL",
    })
    return status, answer["access_token"] if status == 200 else answer


end = time.monotonic() + 1800
while True:
    status, root = login(os.environ["ROOT_CLIENT_ID"], os.environ["ROOT_CLIENT_SECRET"])
    if status == 200:
        break
    if time.monotonic() > end:
        sys.exit("Polaris did not let the administrator in for 30 minutes")
    print("waiting for Polaris:", status, root, flush=True)
    time.sleep(5)


def manage(method, path, body=None, there=(409,)):
    """Calls the management API; an answer of there says that the thing is there already."""
    status, answer = call(method, "/api/management/v1" + path, root, body)
    if status in there:
        return None
    if status not in (200, 201, 204):
        sys.exit(f"{method} {path}: {status} {answer}")
    return answer


with open("/etc/polaris/catalogs.json") as f:
    catalogs = json.load(f)

for i, catalog in enumerate(catalogs):
    name, user = catalog["name"], catalog["name"] + "_engine"
    client_id = os.environ[f"CATALOG_{i}_CLIENT_ID"]
    client_secret = os.environ[f"CATALOG_{i}_CLIENT_SECRET"]

    made = manage("POST", "/catalogs", {"catalog": {
        "type": "INTERNAL",
        "name": name,
        "properties": {"default-base-location": catalog["location"], **catalog.get("properties", {})},
        "storageConfigInfo": {"allowedLocations": [catalog["location"]], **catalog["storage"]},
    }})
    print(f"the catalog {name}:", "was there" if made is None else "made", flush=True)

    # The user, its role, and the role's right in the catalog.
    manage("POST", "/principals", {"principal": {"name": user}})
    manage("POST", "/principal-roles", {"principalRole": {"name": user}})
    manage("PUT", f"/principals/{user}/principal-roles", {"principalRole": {"name": user}})
    manage("POST", f"/catalogs/{name}/catalog-roles", {"catalogRole": {"name": "engine"}})
    manage("PUT", f"/catalogs/{name}/catalog-roles/engine/grants",
           {"grant": {"type": "catalog", "privilege": "CATALOG_MANAGE_CONTENT"}})
    manage("PUT", f"/principal-roles/{user}/catalog-roles/{name}", {"catalogRole": {"name": "engine"}})

    # The Secret's credentials, in place of those Polaris gave the user.
    if login(client_id, client_secret)[0] != 200:
        manage("POST", f"/principals/{user}/reset", {"clientId": client_id, "clientSecret": client_secret}, there=())
        status, answer = login(client_id, client_secret)
        if status != 200:
            sys.exit(f"the credentials of {user} do not work: {status} {answer}")
    print(f"the user {user} works", flush=True)
