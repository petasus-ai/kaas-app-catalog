"""Keeps a Zabbix host for each active device and virtual machine of NetBox that has a primary IP address.

    netbox-import.py setup     once, as Zabbix's administrator: makes the user for the import, then imports
    netbox-import.py           imports, as that user, who may do nothing but this

A host of the import has the tag netbox, with its place in NetBox, such as dcim/devices/12. Every other host is
left alone, and none is ever deleted: what is gone from NetBox, or not active there, is disabled, with its history.
Python's standard library alone.
"""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request

E = os.environ
NETBOX, ZABBIX = E["NETBOX_URL"].rstrip("/"), E["ZABBIX_API"]
PUBLIC = E.get("NETBOX_PUBLIC_URL", "").rstrip("/")
GROUP, USER = E["HOST_GROUP"], "netbox-import"
TEMPLATES = json.loads(E["TEMPLATES"])
KINDS = "dcim/devices", "virtualization/virtual-machines"
MINE = "netbox", "netbox-status", "site", "role", "platform"  # the tags that the import writes
INTERFACES = {"agent": ("1", "10050"), "snmp": ("2", "161")}


def fetch(url, body=None, token=None):
    head = {"Content-Type": "application/json", "Accept": "application/json"}
    if token:
        head["Authorization"] = "Bearer " + token
    request = urllib.request.Request(url, json.dumps(body).encode() if body is not None else None, head)
    with urllib.request.urlopen(request, timeout=60) as answer:
        return json.load(answer)


class Refused(Exception):
    pass


class Zabbix:
    def __init__(self, username, password):
        self.token = None
        self.token = self("user.login", username=username, password=password)

    def __call__(self, method, _list=None, **params):
        body = {"jsonrpc": "2.0", "id": 1, "method": method, "params": params if _list is None else _list}
        answer = fetch(ZABBIX, body, self.token)
        if "error" in answer:
            raise Refused(answer["error"].get("data") or answer["error"]["message"])
        return answer["result"]


def one(zabbix, thing, key, name, make):
    """The number of the thing of that name, made if it is not there."""
    ids = {"usergroup": "usrgrpid", "hostgroup": "groupid", "role": "roleid", "user": "userid"}
    there = zabbix(thing + ".get", output=[ids[thing]], filter={key: name})
    if there:
        return there[0][ids[thing]]
    print("makes the", thing, name)
    return zabbix(thing + ".create", **{key: name}, **make)[ids[thing] + "s"][0]


def setup():
    """The host group, and a user who may change the hosts in it and read the templates, and no more."""
    try:
        admin = Zabbix(E["ADMIN_USERNAME"], E["ADMIN_PASSWORD"])
    except Refused:
        # The administrator has another password by now. All is well if the user is there.
        Zabbix(USER, E["IMPORT_PASSWORD"])
        return
    group = one(admin, "hostgroup", "name", GROUP, {})
    methods = "host.get", "host.create", "host.update", "hostgroup.get", "template.get", "user.logout"
    rules = {"type": 2, "rules": {
        "ui.default_access": 0, "modules.default_access": 0, "actions.default_access": 0,
        "api.access": 1, "api.mode": 1, "api": list(methods)}}
    role = one(admin, "role", "name", "NetBox import", rules)
    admin("role.update", roleid=role, **rules)
    rights = {"gui_access": 3, "hostgroup_rights": [{"id": group, "permission": 3}],
              "templategroup_rights": [{"id": g["groupid"], "permission": 2}
                                       for g in admin("templategroup.get", output=["groupid"])]}
    team = one(admin, "usergroup", "name", "NetBox import", rights)
    admin("usergroup.update", usrgrpid=team, **rights)
    user = one(admin, "user", "username", USER, {
        "passwd": E["IMPORT_PASSWORD"], "roleid": role, "usrgrps": [{"usrgrpid": team}]})
    try:
        Zabbix(USER, E["IMPORT_PASSWORD"])
    except Refused:
        admin("user.update", userid=user, passwd=E["IMPORT_PASSWORD"])


def netbox(kind):
    found, start = [], 0
    while True:
        page = fetch(f"{NETBOX}/api/{kind}/?limit=200&offset={start}&ordering=id", token=E["NETBOX_TOKEN"])
        found += page["results"]
        start += 200
        if not page["next"]:
            return found


def wanted(kind, d):
    """What Zabbix should have for one device. Its config context may say how it is watched."""
    how = (d.get("config_context") or {}).get("zabbix") or {}
    interfaces = how.get("interface", "agent")
    slug = lambda k: (d.get(k) or {}).get("slug")
    tags = {"netbox": f"{kind}/{d['id']}", "netbox-status": d["status"]["value"], "site": slug("site"),
            "role": slug("role"), "platform": slug("platform")}
    return {
        "host": re.sub(r"[^0-9A-Za-z_. -]", "_", d["name"]).strip(),
        "name": d["name"].strip(),
        "ip": d["primary_ip"]["address"].split("/")[0],
        "interfaces": [interfaces] if isinstance(interfaces, str) else interfaces,
        "templates": how.get("templates"),
        "tags": {k: v for k, v in tags.items() if v},
    }


def interface(kind, ip):
    number, port = INTERFACES[kind]
    new = {"type": number, "main": "1", "useip": "1", "ip": ip, "dns": "", "port": port}
    if kind == "snmp":
        # The community is a macro of Zabbix's, which its administrator sets.
        new["details"] = {"version": "2", "bulk": "1", "community": "{$SNMP_COMMUNITY}"}
    return new


def tag_list(tags, others=()):
    return [{"tag": t["tag"], "value": t["value"]} for t in others if t["tag"] not in MINE] + [
        {"tag": k, "value": v} for k, v in tags.items()]


def bring(zabbix, group, templates, want, host):
    """Makes or changes one host. Returns what it did."""
    def numbers(names):
        for name in names:
            if name not in templates:
                print(f"{want['name']}: Zabbix has no template {name!r}")
        return [templates[name] for name in names if name in templates]

    default, ids = numbers(TEMPLATES), numbers(want["templates"] or [])
    if host is None:
        place = want["tags"]["netbox"]
        zabbix("host.create", host=want["host"], name=want["name"], groups=[{"groupid": group}],
               interfaces=[interface(k, want["ip"]) for k in want["interfaces"]],
               templates=[{"templateid": i} for i in ids or default], tags=tag_list(want["tags"]),
               description=f"{PUBLIC}/{place}/" if PUBLIC else "")
        return "made"
    old = {t["tag"]: t["value"] for t in host["tags"] if t["tag"] in MINE}
    change = {}
    if (host["host"], host["name"]) != (want["host"], want["name"]):
        change.update(host=want["host"], name=want["name"])
    if old != want["tags"]:
        change["tags"] = tag_list(want["tags"], host["tags"])
    # A host that a person disabled stays so: it is enabled only when it was disabled for its state in NetBox.
    if old.get("netbox-status") != "active":
        change["status"] = "0"
    # An update names every interface of the host: one that it leaves out is deleted.
    main = {i["type"]: i for i in host["interfaces"] if i["main"] == "1"}
    wants = [(kind, main.get(INTERFACES[kind][0])) for kind in want["interfaces"]]
    moved = {i["ip"] for _, i in wants if i and i["useip"] == "1"} - {want["ip"]}
    interfaces = [{"interfaceid": i["interfaceid"], **({"ip": want["ip"]} if i["ip"] in moved else {})}
                  for i in host["interfaces"]] + [interface(kind, want["ip"]) for kind, i in wants if not i]
    if moved or len(interfaces) > len(host["interfaces"]):
        change["interfaces"] = interfaces
    # Templates are added, and stay when NetBox no longer names them. Only the default ones make room for those that
    # it names, as two templates with the same measurement, such as the ping, do not go together.
    linked = {t["templateid"] for t in host["parentTemplates"]}
    leave = linked & set(default) - set(ids) if ids else set()
    keep = linked - leave | set(ids) or set(default)
    if keep != linked:
        change["templates"] = [{"templateid": i} for i in sorted(keep)]
    if leave:
        change["templates_clear"] = [{"templateid": i} for i in sorted(leave)]
    if change:
        zabbix("host.update", hostid=host["hostid"], **change)
    return "changed" if change else "same"


def sync():
    zabbix = Zabbix(USER, E["IMPORT_PASSWORD"])
    group = zabbix("hostgroup.get", output=["groupid"], filter={"name": GROUP})[0]["groupid"]
    templates = {t["host"]: t["templateid"] for t in zabbix("template.get", output=["host"])}
    hosts = {}
    for h in zabbix("host.get", groupids=[group], output=["host", "name", "status"], selectTags="extend",
                    selectInterfaces="extend", selectParentTemplates=["templateid"]):
        for t in h["tags"]:
            if t["tag"] == "netbox":
                hosts[t["value"]] = h
    did, there = {}, {}
    for kind in KINDS:
        for d in netbox(kind):
            place = f"{kind}/{d['id']}"
            there[place] = d["status"]["value"]
            if d["status"]["value"] != "active":
                continue
            if not d["name"] or not d.get("primary_ip"):
                there[place] = "without a name or a primary IP address"
                did["left out"] = did.get("left out", 0) + 1
                continue
            try:
                result = bring(zabbix, group, templates, wanted(kind, d), hosts.get(place))
            except (Refused, KeyError, TypeError, AttributeError) as e:
                print(f"{d['name']} ({place}): {type(e).__name__}: {e}")
                result = "failed"
            did[result] = did.get(result, 0) + 1
    for place, host in hosts.items():
        state = there.get(place, "gone")
        old = {t["tag"]: t["value"] for t in host["tags"] if t["tag"] in MINE}
        if state != "active" and old.get("netbox-status") != state:
            zabbix("host.update", hostid=host["hostid"], status="1",
                   tags=tag_list({**old, "netbox-status": state}, host["tags"]))
            print(f"{host['name']} is disabled: in NetBox it is {state}")
            did["disabled"] = did.get("disabled", 0) + 1
    print("hosts:", ", ".join(f"{n} {what}" for what, n in did.items()) or "none in NetBox yet", flush=True)
    zabbix("user.logout", _list=[])


if __name__ == "__main__":
    first = sys.argv[1:] == ["setup"]
    # Zabbix and NetBox may be starting: the setup waits for them for long, a later run for two minutes.
    for attempt in range(100 if first else 12):
        try:
            if first:
                setup()
            sync()
            break
        except (OSError, Refused) as e:
            detail = e.read()[:300].decode(errors="replace") if isinstance(e, urllib.error.HTTPError) else ""
            print(type(e).__name__, e, detail, flush=True)
            time.sleep(10)
    else:
        sys.exit(1)
