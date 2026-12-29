import copy
import hashlib
import hmac
import os
import sys
from urllib.parse import quote

from cachelib.redis import RedisCache
from celery.schedules import crontab

from superset.config import APP_ICON as _APP_ICON
from superset.config import TALISMAN_CONFIG as _TALISMAN_CONFIG
from superset.config import THEME_DARK as _THEME_DARK
from superset.config import THEME_DEFAULT as _THEME_DEFAULT

# The packages of the value drivers, after the image's own, which win.
if os.path.isdir("/drivers"):
    sys.path.append("/drivers")

SECRET_KEY = os.environ["SUPERSET_SECRET_KEY"]


def _key(purpose):
    """A key of its own for each purpose, where Superset has one that is the same everywhere."""
    return hmac.new(SECRET_KEY.encode(), purpose.encode(), hashlib.sha256).hexdigest()


GUEST_TOKEN_JWT_SECRET = _key("guest-token")
GLOBAL_ASYNC_QUERIES_JWT_SECRET = _key("async-queries")

SQLALCHEMY_DATABASE_URI = "postgresql+psycopg2://{}:{}@{}:{}/{}".format(
    quote(os.environ["DB_USER"], safe=""),
    quote(os.environ["DB_PASSWORD"], safe=""),
    os.environ["DB_HOST"],
    os.environ["DB_PORT"],
    quote(os.environ["DB_NAME"], safe=""),
)

_CACHE_HOST = os.environ["CACHE_HOST"]
_CACHE_PORT = int(os.environ["CACHE_PORT"])
_CACHE_PASSWORD = os.environ.get("CACHE_PASSWORD") or None


def _redis(db):
    login = ":{}@".format(quote(_CACHE_PASSWORD, safe="")) if _CACHE_PASSWORD else ""
    return f"redis://{login}{_CACHE_HOST}:{_CACHE_PORT}/{db}"


def _cache(prefix, seconds):
    return {
        "CACHE_TYPE": "RedisCache",
        "CACHE_DEFAULT_TIMEOUT": seconds,
        "CACHE_KEY_PREFIX": prefix,
        "CACHE_REDIS_URL": _redis(1),
    }


CACHE_CONFIG = _cache("superset_", 86400)
DATA_CACHE_CONFIG = _cache("superset_data_", 86400)
RESULTS_BACKEND = RedisCache(
    host=_CACHE_HOST, port=_CACHE_PORT, password=_CACHE_PASSWORD, db=1, key_prefix="superset_results_"
)
RATELIMIT_STORAGE_URI = _redis(1)


class CeleryConfig:
    broker_url = _redis(0)
    result_backend = _redis(0)
    broker_connection_retry_on_startup = True
    imports = (
        "superset.sql_lab",
        "superset.tasks.scheduler",
        "superset.tasks.thumbnails",
        "superset.tasks.cache",
    )
    worker_prefetch_multiplier = 1
    task_acks_late = False
    beat_schedule_filename = "/tmp/celerybeat-schedule"
    beat_schedule = {
        "reports.scheduler": {"task": "reports.scheduler", "schedule": crontab(minute="*", hour="*")},
        "reports.prune_log": {"task": "reports.prune_log", "schedule": crontab(minute=0, hour=0)},
    }


CELERY_CONFIG = CeleryConfig

# The gateway before it says which address the browser asked for.
ENABLE_PROXY_FIX = True

# The page counts its visits at scarf.sh by a picture: the browser may not load it.
TALISMAN_CONFIG = copy.deepcopy(_TALISMAN_CONFIG)
TALISMAN_CONFIG["content_security_policy"]["img-src"] = [
    source for source in TALISMAN_CONFIG["content_security_policy"]["img-src"] if "scarf.sh" not in source
]

# Under a path, the server puts the path before the logo's two addresses, and the page puts it there again. The
# server leaves alone what does not begin as its own do, and to the browser /./ is /.
if os.environ.get("SUPERSET_APP_ROOT"):
    APP_ICON = "/." + _APP_ICON
    THEME_DEFAULT, THEME_DARK = copy.deepcopy(_THEME_DEFAULT), copy.deepcopy(_THEME_DARK)
    for _theme in (THEME_DEFAULT, THEME_DARK):
        _theme.setdefault("token", {}).update(brandLogoUrl=APP_ICON, brandLogoHref="/./")

if os.environ.get("SUPERSET_URL"):
    WEBDRIVER_BASEURL_USER_FRIENDLY = os.environ["SUPERSET_URL"] + "/"
WEBDRIVER_BASEURL = "http://127.0.0.1:8088{}/".format(os.environ.get("SUPERSET_APP_ROOT", ""))
