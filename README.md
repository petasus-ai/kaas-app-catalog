# kaas-catalog

[![CI](https://github.com/petasus-ai/kaas-catalog/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/petasus-ai/kaas-catalog/actions/workflows/ci.yml?query=branch%3Amain)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-green)](LICENSE)
[![Coverage](https://codecov.io/gh/petasus-ai/kaas-catalog/branch/main/graph/badge.svg)](https://codecov.io/gh/petasus-ai/kaas-catalog)
[![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2Fpetasus-ai%2Fkaas-catalog.svg?type=shield)](https://app.fossa.com/projects/git%2Bgithub.com%2Fpetasus-ai%2Fkaas-catalog?ref=badge_shield)

The App Catalog of Petasus Kubernetes: what the App Store of a cluster has from the start.

It gives a cluster ready-made Helm apps, and stack templates that install several of them in order and connect them. Writing a
stack template from nothing is hard, so each one is also an example: a user installs it as it is, or copies it and changes the copy.

## What it holds

| | What it is | Where |
|---|---|---|
| **Helm apps** | One app each, such as a database, an operator or a web app | [All the apps](docs/apps.md) |
| **Model apps** | One language model each, with settings for the hardware that it runs on | [The category AI/ML](docs/apps.md#aiml) |
| **Stack templates** | Several apps that work together from the start | [All the templates, with their guides](docs/stacks/README.md) |

Some of the stack templates:

| Area | Examples |
|---|---|
| AI | [Private LLM Chat](docs/stacks/llm-chat.md), [LLM Gateway](docs/stacks/llm-gateway.md), [RAG Platform](docs/stacks/rag-platform.md), [Training Platform](docs/stacks/training-platform.md) |
| Data | [Lakehouse](docs/stacks/lakehouse.md), [Data Pipelines](docs/stacks/data-pipelines.md), [Streaming Analytics](docs/stacks/streaming-analytics.md) |
| DevOps | [Git Server](docs/stacks/git-server.md), [CI/CD Suite](docs/stacks/cicd-suite.md), [Developer Portal](docs/stacks/developer-portal.md) |
| Platform | [Secret Management](docs/stacks/secret-management.md), [Distributed Tracing](docs/stacks/distributed-tracing.md), [Supply Chain Security](docs/stacks/supply-chain-security.md) |
| Web | [WordPress](docs/stacks/wordpress.md), [Three-Tier Web App](docs/stacks/three-tier-web-app.md), [File Sharing and Office](docs/stacks/file-sharing.md) |

To try a new cluster, begin with [WordPress](docs/stacks/wordpress.md): it needs nothing but storage.

## How it works

```
this repository ─build→ an image and a chart ─install→ a cluster ─import→ its App Store ─a user installs→ a project
```

- **An add-on of its own.** The catalog has its own version and upgrades, apart from the console. petasus-resource-manager
  installs it when the site turns it on.
- **It fills the App Store, and installs no app.** The users choose what runs.
- **The level decides how much a cluster gets:** `minimal`, `standard` (the default) or `full`. The examples that need a GPU have a
  switch of their own.
- **New versions come by themselves.** A cluster that can reach the Internet looks for them every hour, and its users decide when to upgrade.
- **It works without the Internet.** A site can keep the images in its own registry. Some apps fetch more than images, and their guides say what.

More: [how the catalog gets into a cluster](docs/architecture/delivery.md) and [where the images come from](docs/architecture/images.md).

## Documentation

| To | Read |
|---|---|
| Use a stack template | [Stack templates](docs/stacks/README.md) |
| Run the model service, backups and checks of a cluster | [Operations](docs/README.md#to-run-it-on-a-cluster) |
| Make an app, a stack template or a model app | [Making Apps and Stacks](docs/authoring/README.md) |
| Write or translate a text that users read | [The languages of the catalog](docs/localization/README.md) |
| Change or release the catalog | [Changing the Catalog](docs/maintaining/changes.md), [New Versions of Others](docs/maintaining/new-versions.md), [Development](docs/maintaining/development.md) |

All of them: [docs](docs/README.md).

## Development

You need Go and Helm.

```sh
make test    # unit tests and the catalog's checks
make check   # all that CI checks: before every commit
```

| Directory | What it has |
|---|---|
| `catalog/` | Stack templates, models, descriptions, icons and levels |
| `charts/` | The Helm charts of the apps |
| `deploy/` | The chart of the add-on |
| `cmd/`, `internal/` | The tool that puts the catalog into a cluster |
| `hack/`, `images/` | The tools of the maintainers, and the images of our own |
| `release/` | The lists of images, with their digests |
| `test/` | The checks of the catalog, and the tests on a cluster |

To send a change from outside the project, read [CONTRIBUTING.md](CONTRIBUTING.md). The rules for every change are in [CLAUDE.md](CLAUDE.md),
for people and AI alike. To report a vulnerability, read [SECURITY.md](SECURITY.md).

## Licenses

This repository is Apache-2.0 ([LICENSE](LICENSE)), unless a file or [NOTICE](NOTICE) says otherwise. `NOTICE` names the code and the
charts of others that it holds, each under its own license. The apps that the charts install have licenses of their own too, and
some ask more of who uses them: [the list of apps](docs/apps.md) names each. The logos in `catalog/icons/apps` are their owners' trademarks, there to
tell the apps apart. llama.cpp's is from [ggml-org/llama-brand](https://github.com/ggml-org/llama-brand), under its
`BRAND-USAGE.md`, which asks to be named.

The name Petasus and its logos are not part of the license: [TRADEMARKS.md](TRADEMARKS.md) says how they may be used.

The catalog carries no Bitnami chart: Broadcom's 2026 terms forbid their free use outside
one's organization. Published charts that bundle some, as Gitea's does, are vendored without them
(`drop` in `hack/vendor/charts`), and the build and the tests refuse a chart that holds one.


[![FOSSA Status](https://app.fossa.com/api/projects/git%2Bgithub.com%2Fpetasus-ai%2Fkaas-catalog.svg?type=large)](https://app.fossa.com/projects/git%2Bgithub.com%2Fpetasus-ai%2Fkaas-catalog?ref=badge_large)