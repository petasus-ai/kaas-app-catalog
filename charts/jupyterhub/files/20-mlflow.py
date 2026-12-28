# MLflow in every notebook (custom.mlflow): its address, an account for each user and its Python
# client.
import json
import secrets
from base64 import b64decode
from urllib.parse import quote

from kubernetes_asyncio.client import ApiException
from tornado.httpclient import AsyncHTTPClient, HTTPClientError
from z2jh import get_config

url = (get_config("custom.mlflow.url") or "").rstrip("/")
admin_secret = get_config("custom.mlflow.adminSecret")


async def read(spawner, name):
    """The username and the password of a Secret, or None."""
    try:
        data = (await spawner.api.read_namespaced_secret(name, spawner.namespace)).data
    except ApiException as e:
        if e.status == 404:
            return None
        raise
    return tuple(b64decode(data[key]).decode() for key in ("username", "password"))


async def call(account, method, path, body=None):
    request = {
        "method": method,
        "auth_username": account[0],
        "auth_password": account[1],
        "headers": {"Content-Type": "application/json"},
        "body": json.dumps(body) if body else None,
    }
    return await AsyncHTTPClient().fetch(f"{url}/api/2.0/mlflow/users/{path}", **request)


async def account(spawner):
    """Gives the user an account in MLflow, jupyter-<name>, whose password the Secret
    jupyter-<name>-mlflow has: MLflow then writes the user's name on what they make, and lets no other user change it."""
    # One for all servers of the user, by the name KubeSpawner makes of theirs for Kubernetes.
    name = spawner._expand_user_properties("jupyter-{username}-mlflow")
    user = await read(spawner, name)
    if not user:
        user = (f"jupyter-{spawner.user.name}", secrets.token_urlsafe(24))
        secret = {"metadata": {"name": name}, "stringData": {"username": user[0], "password": user[1]}}
        await spawner.api.create_namespaced_secret(spawner.namespace, secret)
    spawner.environment = {
        **spawner.environment,
        "MLFLOW_TRACKING_USERNAME": {"valueFrom": {"secretKeyRef": {"name": name, "key": "username"}}},
        "MLFLOW_TRACKING_PASSWORD": {"valueFrom": {"secretKeyRef": {"name": name, "key": "password"}}},
    }
    try:
        await call(user, "GET", f"get?username={quote(user[0], safe='')}")
        return
    except HTTPClientError as e:
        if e.code != 401:
            raise
    admin = await read(spawner, admin_secret)
    body = {"username": user[0], "password": user[1]}
    try:
        await call(admin, "POST", "create", body)
    except HTTPClientError as e:
        if e.code != 400:
            raise
        # It is there, with another password.
        await call(admin, "PATCH", "update-password", body)


async def before_start(spawner):
    try:
        await account(spawner)
    except Exception:
        # A notebook without MLflow is better than none.
        spawner.log.exception("no MLflow account for %s", spawner.user.name)


if url:
    image = get_config("custom.mlflow.image")
    path = "/opt/mlflow-client"
    c.KubeSpawner.environment = {  # noqa: F821
        "MLFLOW_TRACKING_URI": url,
        "MLFLOW_DISABLE_TELEMETRY": "true",
        "PYTHONPATH": path,
        # The name an MLflow without sign-in writes on a run.
        "LOGNAME": lambda spawner: spawner.user.name,
        **get_config("singleuser.extraEnv", {}),
    }
    if admin_secret:
        c.KubeSpawner.pre_spawn_hook = before_start  # noqa: F821

    # In MLflow's image: copies MLflow and those of its requirements that are Python alone, which
    # work with any version of it, and puts them last on the path (sitecustomize.py), so that the
    # notebook image's own packages come first.
    copy = f"""
import importlib.metadata as metadata, pathlib, re, shutil
to = pathlib.Path("{path}")
seen = set()
def copy(name):
    name = re.sub("[-_.]+", "-", name).lower()
    if name in seen:
        return
    seen.add(name)
    try:
        dist = metadata.distribution(name)
    except metadata.PackageNotFoundError:
        return
    if "Root-Is-Purelib: true" in (dist.read_text("WHEEL") or ""):
        for f in dist.files or []:
            if ".." in f.parts or "__pycache__" in f.parts or f.parts[:3] == ("mlflow", "server", "js"):
                continue
            if f.locate().is_file():
                (to / "packages" / f).parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(f.locate(), to / "packages" / f)
    for r in dist.requires or []:
        if "extra ==" not in r:
            copy(re.match("[A-Za-z0-9._-]+", r)[0])
copy("mlflow")
# Not in a virtual environment, which has only what its user installs.
(to / "sitecustomize.py").write_text(
    "import sys\\nif sys.prefix == sys.base_prefix:\\n    sys.path.append('{path}/packages')\\n"
)
"""
    c.KubeSpawner.init_containers = [  # noqa: F821
        *get_config("singleuser.initContainers", []),
        {
            "name": "mlflow-client",
            "image": f"{image['registry']}/{image['repository']}:{image['tag']}",
            "command": ["python", "-c", copy],
            "resources": {"requests": {"cpu": "50m", "memory": "64Mi"}, "limits": {"memory": "512Mi"}},
            "securityContext": {
                "runAsUser": 1000,
                "allowPrivilegeEscalation": False,
                "capabilities": {"drop": ["ALL"]},
            },
            "volumeMounts": [{"name": "mlflow-client", "mountPath": path}],
        },
    ]
    c.KubeSpawner.volumes["mlflow-client"] = {"name": "mlflow-client", "emptyDir": {}}  # noqa: F821
    c.KubeSpawner.volume_mounts["mlflow-client"] = {  # noqa: F821
        "name": "mlflow-client",
        "mountPath": path,
        "readOnly": True,
    }
