# kaas-catalog

Instructions for working in this repository, for anyone changing it, person or AI. [README.md](README.md) says what the catalog
is, and [docs](docs/README.md) has the rest.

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

## Commit messages

```
Fix: the gateway keeps a stream open while a model thinks

Why the change was needed, and what the diff does not show, in lines of
at most 72 columns.

- A list has one item for each thing, and the lines after the first are
  indented by two spaces.

Signed-off-by: Your Name <you@example.com>
```

- **The title** has a type and at most 72 columns in all, and no period: `Feat`, `Fix`, `Docs`, `Chore`, `Refactor`, `Test` or `CI`. GitHub cuts a longer one.
- **The body** is wrapped at 72 columns. Every commit has one, also a small one, and it does not only repeat the title. A merge lists the commits that it
  brings (`git merge --log`).
- **Every commit is signed off,** those of the maintainers and of AI agents too: `git commit -s`, which adds the last line with the name and address of
  the git settings ([why](CONTRIBUTING.md#sign-your-commits-off)). Merges need it too. An AI agent signs off as the person it works for, never as itself.

## Every text users read is in all five languages

The console offers `en`, `ko`, `zh` (Simplified Chinese), `tc` (Traditional Chinese, Taiwan) and `ja`. Its users read each
of them, so a missing language, an English text in another one and a wrong term are defects, as in ks-console. These texts are the catalog's:

| Text | Where |
|---|---|
| The description of an app | `catalog/descriptions/<chart>.yaml` |
| The description of a stack template, and of each of its `outputs` | `description` and `descriptions` in `catalog/templates` |
| The `label` and `description` of each parameter, and its `effect` where it has one | the same file |
| The description of a model | `description` and `descriptions` in `catalog/models` |

When you add or reword one, however small the change, settle the terms first and translate second:

1. **Write the English** so that a reader who is not a native speaker understands it at the first reading, in the sentences of
   [the glossary](docs/localization/glossary.md) where it has one for the case.
2. **Settle the terms.** Look each one up in the console's glossaries (`docs/localization/glossary-<language>.md` in ks-console), which decide, and then in
   the catalog's, which has what the console's lack. Where both lack it, find what vendors publish in that region, and add the row to the
   catalog's glossary in the same commit, before you translate. [How](docs/localization/README.md#adding-a-term).
3. **Translate each language from the English,** in the same commit. Never make `tc` from `zh`, or `ja` from either. Do not leave a language for later,
   and do not fill one with the English.
4. **If you change the English, change every language that said the same thing.** No test sees that a translation is of the English before.
5. **If you change a term or a recurring sentence,** change every text that has it, in all files, and the glossary, in the same commit.
6. **Read each text again on its own,** as its reader will, after you compared it with the English. An AI agent gives this reading to another
   agent that has not seen the text, one for each language.
7. **Run `go test ./test/catalog -run 'Language|Glossary|Chinese'`.** It fails where a language is missing, where a text has a form the glossary rules
   out, characters of another language or a space that a line break left. It does not read for meaning: that is yours.

## Work that has an approved mockup is done when it is the same

A mockup that the user approved is the requirement, also for what this repository gives to its screens: apps, stack templates, models, descriptions
and what the gateway does. Passing tests do not show that the result is what was approved.

1. **Before you write code, sort every item of the mockup:** can be built as drawn, needs a function that is missing, cannot be built. Show the user
   the last two groups in one table, with what you propose, and ask once. Never leave an item out or replace it on your own and tell it afterwards.
2. **An item is done when what is behind it works.** No setting without an effect, and no number that nobody measured.
3. **Report it as done only with the proof:** for a screen, the mockup and the built screen side by side, compared by someone who did not build it, and
   in every case the list of all that still differs, each with its reason, and what was not tried, such as a real cluster or a GPU. Without these, say
   that the work is in progress.

The screens are in ks-console, whose `CLAUDE.md` has the whole procedure. The words follow the glossaries, also where a mockup has others.

## What a change brings with it

CI fails when one of these is forgotten. For a new version of another's chart or image, `make bump` does all of it: write the
version, run it, read what it says is left.

| You changed | Do this in the same commit |
|---|---|
| A chart or an image | Raise `version` in its `Chart.yaml`: a published version never changes, and `make check-published` fails. The image carries one version of each chart, so every stack template that names the chart takes the new one. |
| A stack template | Never change a released version: rename the file to the next version, and change `metadata.name` and `spec.version` with it. Then the table in `docs/stacks/README.md`, and the tests that name the old version (`git grep <name>-<old version>`). |
| A text that users read | All five languages, and the glossary where a term is new: [above](#every-text-users-read-is-in-all-five-languages) |
| The version, the description or the license of a chart | `make apps`, which writes `docs/apps.md` |
| An image of a chart, or the name or version of a chart or a stack | `make images`, which writes `release/catalog-images.yaml`, `release/image-digests.yaml` and the Job chart's `images.yaml` |
| A model in `catalog/models` | `make models apps images` |
| A type in `internal/apis` | `make generate` |

## After a push

Look at the result of the workflows **CI** and **Image**. Fix what fails before you go on with other work.
