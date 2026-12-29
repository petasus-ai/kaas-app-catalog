"""Waits for the registry's database, and makes its tables where they are missing.

Two servers that start at once would both make them, and one would fail, so each waits for a lock first
when the registry is a PostgreSQL.
"""

import sys
import time

from feast import FeatureStore
from feast.repo_config import load_repo_config
from pathlib import Path

for attempt in range(60):
    try:
        config = load_repo_config(Path("/etc/feast"), Path("/etc/feast/feature_store.yaml"))
        path = str(getattr(config.registry, "path", ""))
        lock = None
        if path.startswith("postgresql"):
            import psycopg

            lock = psycopg.connect(path.replace("postgresql+psycopg://", "postgresql://"), connect_timeout=5)
            lock.execute("SELECT pg_advisory_xact_lock(6566)")
        FeatureStore(config=config).list_entities()
        if lock:
            lock.rollback()
            lock.close()
        print("the registry is ready")
        sys.exit(0)
    except Exception as e:  # Whatever it is, the last try says it.
        print(f"waiting for the registry: {type(e).__name__}: {str(e).splitlines()[0] if str(e) else ''}", flush=True)
        time.sleep(5)
sys.exit("the registry's database did not answer in five minutes")
