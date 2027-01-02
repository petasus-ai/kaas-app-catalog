# The Database of a Stack

Twenty-three stack templates keep their data in PostgreSQL run by the operator CloudNativePG, which copies the
data to three servers and puts another in place of the main one when it fails:

| Template | Project | Databases |
|---|---|---|
| [CI/CD Suite](cicd-suite.md) | `cicd-suite` | `gitea-db`, `sonarqube-db` |
| [Distributed Inference](distributed-inference.md) | `distributed-inference` | `litellm-db` |
| [File Sharing and Office](file-sharing.md) | `file-sharing` | `files-db` |
| [Lakehouse](lakehouse.md) | `lakehouse` | `polaris-db`, `metabase-db` |
| [LLM Gateway](llm-gateway.md) | `llm-gateway` | `litellm-db`, `langfuse-db` |
| [ML Workbench](ml-workbench.md) | `ml-workbench` | `mlflow-db` |
| [RAG Platform](rag-platform.md) | `rag-platform` | `dify-db` |
| [Training Platform](training-platform.md) | `training-platform` | `training-db` |
| [Customer Support](customer-support.md) | `customer-support` | `zammad-db`, `metabase-db` |
| [Data Analytics](data-analytics.md) | `data-analytics` | `dagster-db`, `superset-db` |
| [Developer Portal](developer-portal.md) | `developer-portal` | `gitea-db`, `backstage-db` |
| [ERP with Analytics](erp-analytics.md) | `erp-analytics` | `superset-db` |
| [Event-Driven App](event-driven-app.md) | `event-driven-app` | `temporal-db` |
| [Infrastructure Monitoring](infrastructure-monitoring.md) | `infrastructure-monitoring` | `netbox-db`, `zabbix-db` |
| [Model Serving](model-serving.md) | `model-serving` | `mlflow-db` |
| [Team Collaboration](team-collaboration.md) | `team-collaboration` | `mattermost-db`, `openproject-db` |
| [Vision Training](vision-training.md) | `vision-training` | `labelstudio-db` |
| [Voice Assistant](voice-assistant.md) | `voice-assistant` | `litellm-db`, `open-webui-db` |
| [Agent Builder](agent-builder.md) | `agent-builder` | `litellm-db`, `langflow-db` |
| [Data Catalog](data-catalog.md) | `data-catalog` | `datahub-db` |
| [Data Pipelines](data-pipelines.md) | `data-pipelines` | `airflow-db`, `polaris-db` |
| [ML Pipelines](ml-pipelines.md) | `ml-pipelines` | `mlflow-db` |
| [Supply Chain Security](supply-chain-security.md) | `supply-chain-security` | `dependency-track-db` |

This page is for the user who installs one of them. The examples are for `files-db` in the project
`file-sharing`.

## Before the first of these stacks

Install the app `cloudnative-pg` from the App Store, once for the whole cluster, in a project of its own,
such as `cloudnative-pg`, with its default values. You need the `cluster-admin` role. The templates
appear under **Stacks** within 10 minutes after.

Leave the app there while any of these databases is. Without it they run on, but nothing takes over for a
server that fails. If it was deleted, install it again with the same name in the same project.

## One server or three

The parameter `dbReplicas` is the number of servers of each database: `3` by default, or `1`.

| | `3` | `1` |
|---|---|---|
| A node is drained, or a server is stopped in order | Another takes over within seconds | The database is away until the server is back |
| A server dies | Another takes over, after half a minute or so | The same |
| Two of the three servers die at once | If the one left may lack confirmed data, the database waits until one of the two is back, and loses nothing | |
| A node is lost for good | The data is on the other servers, if they are on other nodes | The data is lost, if the volume was on that node |
| Volumes and memory | Three times as much | |

Each commit waits until a second server has it, and a server takes over only when it is sure that it has every
confirmed commit. While the database waits for a second server, applications cannot connect, though the status
may still say `Cluster in healthy state`. Bring the servers or their nodes back, and it goes on by itself. If their
volumes are lost for good, a person has to decide to go on with what the last server has: `kubectl cnpg promote`,
of the [plugin of CloudNativePG](https://cloudnative-pg.io/docs/current/kubectl-plugin), does it, and what this
server lacks is gone.

With three, give the cluster three nodes or more: the servers go to different nodes where there are enough.

You can change it later, in both directions, with a new value of the parameter. The data stays.

**The other parts of the stack still have one replica each**, such as the S3 storage, the cache and the
application itself. (The LLM Gateway has more of some: see [its limits](llm-gateway.md#limits).) Three database servers protect the database, and do not make the whole stack one that
never stops.

## See how it is

```sh
kubectl get clusters.postgresql.cnpg.io files-db -n file-sharing
```

`READY` is the number of servers that run, and `PRIMARY` the one that takes the writes. To run SQL:

```sh
kubectl exec -it -n file-sharing files-db-1 -c postgres -- psql nextcloud
```

A change needs the primary: use its name in place of `files-db-1`.

## Backups

**The stacks make no backup by themselves.** Three servers are not one: what is deleted by mistake is deleted on all
three at once.

The console backs up the databases of a project to an S3 store outside the cluster, all the time, and restores
a database as it was at any moment kept: make a policy in **Cluster Settings** > **Backup**, with the method
**PostgreSQL databases** and the stack's project. [Backup and Restore](../operations/backup.md) says how. Nothing in the stack
changes for it, and its servers restart once, one after another.

On a platform without that page, the app `postgresql-cluster`, which makes these databases, can do the same. To turn
it on, copy the template, and add this to the values of the database's task:

```yaml
backup:
  enabled: true
  endpoint: https://s3.example.com   # empty for AWS
  bucket: backups
  secret: backup-s3                  # a Secret of the project, with the keys accessKey and secretKey
```

The comments of the app's values say more, and how to restore. Use one of the two for a database, not both.

A backup of the database alone is not enough for a stack that has files elsewhere too: the stack's guide says
what belongs together.

## After you delete the stack

**The database runs on**, with its data and its password, and still takes memory and volumes. The stack
installed again takes it back as it is.

To delete it for good, with all its data:

```sh
kubectl delete clusters.postgresql.cnpg.io files-db -n file-sharing
kubectl delete secret files-db -n file-sharing
```

This deletes its volumes too. Delete the stack's other volumes and Secrets with it, as its guide says.
