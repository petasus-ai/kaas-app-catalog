"""The connections of the value databases: made when they are not there, and their address and password put right."""

import json
import os
import uuid

from sqlalchemy.engine.url import make_url
from superset.app import create_app

SETTINGS = {
    "allow_ctas",
    "allow_cvas",
    "allow_dml",
    "allow_file_upload",
    "allow_run_async",
    "cache_timeout",
    "expose_in_sqllab",
    "extra",
}

app = create_app()
with app.app_context():
    from superset import db
    from superset.commands.database.sync_permissions import SyncPermissionsCommand
    from superset.models.core import Database

    with open("/etc/superset/databases.json", encoding="utf-8") as file:
        wanted = json.load(file)
    made = []
    for number, entry in enumerate(wanted):
        name = entry["name"]
        # The same everywhere, so a dashboard exported from one Superset finds its connection in another; and it
        # finds the connection here after somebody gave it another name on the page.
        ident = uuid.uuid5(uuid.NAMESPACE_URL, "connection:" + name)
        found = db.session.query(Database)
        connection = found.filter_by(uuid=ident).first() or found.filter_by(database_name=name).first()
        url = make_url(entry["uri"])
        if entry.get("passwordSecret"):
            url = url.set(password=os.environ[f"DATABASE_{number}_PASSWORD"])
        if connection is None:
            settings = entry.get("settings") or {}
            if unknown := set(settings) - SETTINGS:
                raise SystemExit(f"databases: {name}: no such settings: {', '.join(sorted(unknown))}")
            if isinstance(settings.get("extra"), dict):
                settings["extra"] = json.dumps(settings["extra"])
            connection = Database(database_name=name, uuid=ident, **settings)
            connection.set_sqlalchemy_uri(url.render_as_string(hide_password=False))
            db.session.add(connection)
            made.append(connection)
            print("made the connection", name)
        elif connection.sqlalchemy_uri_decrypted != url.render_as_string(hide_password=False):
            connection.set_sqlalchemy_uri(url.render_as_string(hide_password=False))
            print("changed the address or password of the connection", connection.database_name)
    db.session.commit()

    # The rights to its schemas, one by one, which roles may be given. It asks the database, which may not be up
    # yet: then the page's own button, Sync Permissions, does it later.
    for connection in made:
        try:
            SyncPermissionsCommand(connection.id, os.environ["ADMIN_USERNAME"], db_connection=connection).run()
        except Exception as error:  # pylint: disable=broad-except
            db.session.rollback()
            print("no rights to the schemas of", connection.database_name, "yet:", repr(error))
