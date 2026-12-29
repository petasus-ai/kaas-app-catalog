"""Makes the work pool, or writes its template again: Prefect's own template for Kubernetes, with the
chart's settings of a run's Job as the defaults."""

import asyncio
import json
import os

from prefect.client.orchestration import get_client
from prefect.client.schemas.actions import WorkPoolCreate, WorkPoolUpdate
from prefect.exceptions import ObjectNotFound
from prefect_kubernetes.worker import KubernetesWorker

with open("/etc/prefect-worker/jobs.json") as f:
    jobs = json.load(f)

template = KubernetesWorker.get_default_base_job_template()

variables = template["variables"]["properties"]
for name, value in jobs["defaults"].items():
    if name not in variables:
        raise SystemExit(f"Prefect's template has no variable {name}")
    if value not in (None, ""):
        variables[name]["default"] = value

spec = template["job_configuration"]["job_manifest"]["spec"]["template"]["spec"]
spec.update(jobs["pod"])
spec["containers"][0].update(jobs["container"])


async def main():
    name = os.environ["POOL_NAME"]
    async with get_client() as client:
        # The server may start beside the worker.
        for _ in range(150):
            error = await client.api_healthcheck()
            if error is None:
                break
            print(f"waiting for the server at {os.environ['PREFECT_API_URL']}: {error}", flush=True)
            await asyncio.sleep(4)
        else:
            raise SystemExit("the server does not answer")
        try:
            pool = await client.read_work_pool(name)
        except ObjectNotFound:
            await client.create_work_pool(
                WorkPoolCreate(name=name, type="kubernetes", base_job_template=template)
            )
            print(f"made the work pool {name}")
            return
        if pool.type != "kubernetes":
            raise SystemExit(f"the work pool {name} is of the type {pool.type}, not kubernetes")
        await client.update_work_pool(name, WorkPoolUpdate(base_job_template=template))
        print(f"wrote the template of the work pool {name}")


asyncio.run(main())
