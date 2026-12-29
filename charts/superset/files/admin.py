"""The first administrator, when there is no user yet."""

import os

from superset.app import create_app

app = create_app()
with app.app_context():
    users = app.appbuilder.sm
    if users.count_users() == 0:
        admin = users.add_user(
            username=os.environ["ADMIN_USERNAME"],
            first_name=os.environ["ADMIN_FIRST_NAME"],
            last_name=os.environ["ADMIN_LAST_NAME"],
            email=os.environ["ADMIN_EMAIL"],
            role=users.find_role("Admin"),
            password=os.environ["ADMIN_PASSWORD"],
        )
        if not admin:
            raise SystemExit("the administrator could not be made")
        print("made the administrator", admin.username)
