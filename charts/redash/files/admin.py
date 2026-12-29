"""The organization and its administrator, when there is none yet: else the first visitor makes them."""

import os
import sys

sys.path.insert(0, "/app")

from redash.app import create_app  # noqa: E402

app = create_app()
with app.app_context():
    from redash.handlers.setup import create_org
    from redash.models import Organization

    if Organization.query.count() == 0:
        create_org(
            os.environ["ORGANIZATION"],
            os.environ["ADMIN_NAME"],
            os.environ["ADMIN_EMAIL"],
            os.environ["ADMIN_PASSWORD"],
        )
        print("made the organization and its administrator")
