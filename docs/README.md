# Guides

How to use the stack templates of the App Catalog.

| Guide | Template |
|---|---|
| [Git Server (Gitea)](git-server.md) | `git-server` |
| [Three-Tier Web App](three-tier-web-app.md) | `three-tier-web-app` |
| [Private LLM Chat](llm-chat.md) | `llm-chat` |
| [Private LLM Chat (CPU)](llm-chat-cpu.md) | `llm-chat-cpu` |
| [WordPress](wordpress.md) | `wordpress` |
| [CI/CD Suite (Gitea, SonarQube)](cicd-suite.md) | `cicd-suite` |
| [Distributed Inference](distributed-inference.md) | `distributed-inference` |
| [Distributed Inference Base](distributed-inference-base.md) | `distributed-inference-base` |
| [Distributed Tracing](distributed-tracing.md) | `distributed-tracing` |
| [File Sharing and Office](file-sharing.md) | `file-sharing` |
| [Lakehouse](lakehouse.md) | `lakehouse` |
| [LLM Gateway](llm-gateway.md) | `llm-gateway` |
| [ML Workbench](ml-workbench.md) | `ml-workbench` |
| [RAG Platform](rag-platform.md) | `rag-platform` |
| [Secret Management](secret-management.md) | `secret-management` |
| [Slurm Cluster](slurm-cluster.md) | `slurm-cluster` |
| [Streaming Analytics](streaming-analytics.md) | `streaming-analytics` |
| [Training Platform](training-platform.md) | `training-platform` |
| [Customer Support](customer-support.md) | `customer-support` |
| [Data Analytics](data-analytics.md) | `data-analytics` |
| [Developer Portal (Backstage, Gitea)](developer-portal.md) | `developer-portal` |
| [Document Q&A](document-qa.md) | `document-qa` |
| [ERP with Analytics](erp-analytics.md) | `erp-analytics` |
| [Event-Driven App](event-driven-app.md) | `event-driven-app` |
| [Infrastructure Monitoring](infrastructure-monitoring.md) | `infrastructure-monitoring` |
| [IoT Monitoring](iot-monitoring.md) | `iot-monitoring` |
| [Model Serving](model-serving.md) | `model-serving` |
| [Team Collaboration](team-collaboration.md) | `team-collaboration` |
| [Vision Training](vision-training.md) | `vision-training` |
| [Voice Assistant](voice-assistant.md) | `voice-assistant` |
| [Agent Builder](agent-builder.md) | `agent-builder` |
| [Change Data Capture](change-data-capture.md) | `change-data-capture` |
| [Data Catalog](data-catalog.md) | `data-catalog` |
| [Data Pipelines](data-pipelines.md) | `data-pipelines` |
| [Experiment Tracking](experiment-tracking.md) | `experiment-tracking` |
| [ML Pipelines](ml-pipelines.md) | `ml-pipelines` |
| [Supply Chain Security](supply-chain-security.md) | `supply-chain-security` |

To install the model service of a cluster and to run it, with its models, keys and limits: [Model Service for Administrators](model-service-admin.md).

To back up projects, databases and the platform's settings, and to restore them: [Backup and Restore](backup.md).

What twenty-three of them share: [the database of a stack](postgresql.md), PostgreSQL on three servers.

The Helm apps, with their versions and licenses: [Helm apps](apps.md).

The metrics of the apps, on the dashboards of the platform: [Monitoring the apps](monitoring.md).

What the console checks by itself, and the file it makes for technical support: [Checks and Support Bundles](platform-checks.md).

To keep records and logs outside the cluster for years, and to export them with a signature: [Record Retention and Log Receivers](record-retention.md).

To make your own, or to add to the catalog: [Making apps and stacks](authoring.md), where to begin, the rules and the way to a
release; [Making a Helm app](authoring-apps.md); [Making a stack template](authoring-stacks.md);
[Adding a model](authoring-models.md);
[The languages of the catalog](localization/README.md), for every text that users read, with its [glossary](localization/glossary.md).

The values of a model server that the console and other programs set: [The Model Server's Values](model-server-values.md).

For maintainers: [Catalog roadmap](roadmap.md), what the catalog should hold next.
