# Makes the account for programs, once, and leaves it alone when it is there: its password may
# have been changed since. The server makes the administrator's itself.
import os

from mlflow.server.auth.config import read_auth_config
from mlflow.server.auth.sqlalchemy_store import SqlAlchemyStore

store = SqlAlchemyStore()
store.init_db(read_auth_config().database_uri)
name = os.environ["CLIENT_USERNAME"]
if not store.has_user(name):
    store.create_user(name, os.environ["CLIENT_PASSWORD"])
    print("made the account", name)
