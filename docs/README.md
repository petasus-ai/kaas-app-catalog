# Documentation

The documents of the catalog, by who reads them. [The README of the repository](../README.md) says what the catalog is.

## To use it

| Document | What it has |
|---|---|
| [Stack templates](stacks/README.md) | All the templates, with a guide for each |
| [The database of a stack](stacks/postgresql.md) | PostgreSQL on three servers, which twenty-three of the templates share |
| [Helm apps](apps.md) | All the apps, with their levels, versions and licenses |

## To run it on a cluster

| Document | What it has |
|---|---|
| [Model Service for Administrators](operations/model-service-admin.md) | The model service of a cluster, with its models, keys and limits: how to install it and run it |
| [Backup and Restore](operations/backup.md) | Backups of projects, databases and the platform's settings |
| [Monitoring the apps](operations/monitoring.md) | The metrics of the apps, on the dashboards of the platform |
| [Checks and Support Bundles](operations/platform-checks.md) | What the console checks by itself, and the file it makes for technical support |
| [Record Retention and Log Receivers](operations/record-retention.md) | Records and logs kept outside the cluster for years, and exported with a signature |

## How it works

| Document | What it has |
|---|---|
| [How the Catalog Gets into a Cluster](architecture/delivery.md) | The levels, the import, when a template is made, what the catalog expects of other components, and what stays |
| [How a Cluster Gets New Versions by Itself](architecture/updates.md) | The hourly look for updates, what does not come, its settings and its record, and how to take a version back |
| [What the Catalog Publishes](architecture/publishing.md) | The Helm repository and the signed list on GitHub Pages, how a build goes, its key and its limits |
| [Where the Images Come From](architecture/images.md) | The mirror of a site, the copies of Docker Hub's images, LiteLLM's image, and digests |
| [The Values of the Model Server](model-server-values.md) | The values that the console and other programs set |

## To make an app, a stack or a model

| Document | What it has |
|---|---|
| [Making Apps and Stacks](authoring/README.md) | Where to begin, the rules, and the way to a release |
| [Making a Helm App](authoring/helm-apps.md) | The chart, with an example to copy |
| [Making a Stack Template](authoring/stack-templates.md) | The template, with an example to copy |
| [Adding a Model](authoring/models.md) | The model file, its profiles and their tests |
| [The languages of the catalog](localization/README.md) | The rules for every text that users read, with the [glossary](localization/glossary.md) |

## To maintain it

| Document | What it has |
|---|---|
| [Changing the Catalog](maintaining/changes.md) | What each kind of change needs, in short |
| [New Versions of Others](maintaining/new-versions.md) | Renovate and the news of models: what merges by itself, what a person decides, and how to set it up |
| [Patches](maintaining/patches.md) | The deadlines for a vulnerability, and how a site without the Internet gets a release |
| [Development](maintaining/development.md) | The `make` targets, the tests, and the secrets that publishing needs |
| [Catalog roadmap](maintaining/roadmap.md) | What the catalog should hold next |

## Where a new document goes

Into the directory of its readers, with a line in this page. The guide of a stack template is `stacks/<name>.md`, with its line in
[the table of templates](stacks/README.md).

`apps.md` and `model-server-values.md` stay at the top: released charts name them by that path, and a released chart never changes.
