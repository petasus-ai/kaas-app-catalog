# The first administrator of the sign-in with names and passwords: made from the Secret before
# anyone can open the page. By itself, that sign-in lets the first who signs up as admin be it.
import os

from nativeauthenticator import NativeAuthenticator
from z2jh import get_config


class CatalogAuthenticator(NativeAuthenticator):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        name = os.environ["ADMIN_USERNAME"]
        self.admin_users.add(name)
        if not self.user_exists(name):
            if not self.create_user(name, os.environ["ADMIN_PASSWORD"]):
                raise ValueError("the administrator in the Secret has no valid name or password")


if get_config("hub.config.JupyterHub.authenticator_class") == "native":
    c.JupyterHub.authenticator_class = CatalogAuthenticator
    # Whom an administrator let in, which the sign-in itself checks.
    c.NativeAuthenticator.allow_all = True
