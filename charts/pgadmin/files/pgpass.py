# Writes the passwords of the servers in servers.json, from the environment (PASSWORD_<n>), to the
# file of the first user's storage that those servers name as their passfile. It runs before each
# start of pgAdmin, so a password that changed is taken over.
import json
import os

email = os.environ["PGADMIN_DEFAULT_EMAIL"]
# The folder pgAdmin gives a user (preprocess_username in pgadmin/utils/paths.py).
user = email if not email[0].isdigit() else "pga_user_" + email
folder = "/var/lib/pgadmin/storage/" + user.replace("@", "_").replace("/", "slash")


def field(value):
    return str(value).replace("\\", "\\\\").replace(":", "\\:")


lines = []
for n, s in json.load(open("/setup/servers.json"))["Servers"].items():
    password = os.environ.get("PASSWORD_" + n)
    if password:
        lines.append(":".join([field(s["Host"]), str(s["Port"]), "*", field(s["Username"]), field(password)]))

os.makedirs(folder, mode=0o700, exist_ok=True)
file = folder + "/.pgpass"
with open(os.open(file, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as f:
    f.write("".join(line + "\n" for line in lines))
