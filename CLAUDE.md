# kaas-app-catalog

Instructions for working in this repository, for anyone changing it, person or AI. [README.md](README.md) says how the catalog is made.

## Run what CI runs before every commit

A push to any branch starts [CI](.github/workflows/ci.yml), and one unformatted line fails it before a single test has run. So check here first, and commit only when it all passes:

```sh
make fmt    # formats the Go files, tests included
git add -A  # the last check compares the lists it writes with what is staged
make check  # what CI checks: about 5 minutes, and it needs the internet and helm
```

- **After every change of a Go file, a test or a one-line fix included,** run at least `make check-format vet`. It takes seconds. An editor or an AI agent that writes files does not format them.
- **To save time, run the slow parts side by side:** `make test`, `make test-integration`, and the rest. Do not leave one out because the change looks small. A new chart version alone breaks the tests that name it.
- **A check that fails is fixed, not skipped.** If it failed before your change, fix it in a commit of its own.
- **A new test begins with `t.Parallel()`.** The tests render every chart many times. One after the other they took 9 minutes on a slow machine, and Go
  stops a package after 10. Only a test that sets an environment variable or changes directory cannot have it.
- **When you change what CI checks, change `make check` with it,** and the other way round.

## What a change brings with it

CI fails when one of these is forgotten:

| You changed | Do this in the same commit |
|---|---|
| A chart or an image | Raise `version` in its `Chart.yaml`. The image carries one version of each chart, so every stack template that names the chart takes the new one. |
| A stack template | Never change a released version: rename the file to the next version, and change `metadata.name` and `spec.version` with it. Then the table in `README.md`, and the tests that name the old version (`git grep <name>-<old version>`). |
| The version, the description or the license of a chart | `make apps`, which writes `docs/apps.md` |
| An image of a chart, or the name or version of a chart or a stack | `make images`, which writes `release/catalog-images.yaml`, `release/image-digests.yaml` and the Job chart's `images.yaml` |
| A model in `catalog/models` | `make models apps images` |
| A type in `internal/apis` | `make generate` |

## After a push

Look at the result of the workflows **CI** and **Image**. Fix what fails before you go on with other work.
