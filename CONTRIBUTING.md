# Contributing

Thank you for helping with the catalog. This page is for everybody who sends a change from outside the project.

## Before you start

- **A bug or a small fix:** open a pull request. An issue first is not needed.
- **A vulnerability:** do not open an issue. [SECURITY.md](SECURITY.md) says how to report it in private.
- **A new app, stack template or model, or a large change:** open an issue first, and say what it is for. Not everything fits: the license of an app
  and who maintains it count as much as what it does.

## Make the change

1. Read [CLAUDE.md](CLAUDE.md). It has the rules for a change, for people and AI alike. [Making Apps and Stacks](docs/authoring/README.md) has the
   steps and examples to copy.
2. Write the message of each commit [as CLAUDE.md says](CLAUDE.md#commit-messages): a title of at most 72 columns, and a body wrapped at 72.
3. Add tests with the change. A new function comes with tests that show that it works, and a fix with a test that fails without it.
   [Development](docs/maintaining/development.md#the-tests) says where they are.
4. Run `make fmt`, `git add -A` and `make check` before you commit. You need Go, Helm and the Internet.
5. Texts that users read are in five languages. If you cannot write one of them, say so in the pull request, and we complete it before the merge.
6. Open the pull request, and say what changes for users and how you tried it. CI starts once a maintainer has approved it.

## The license of what you send

- **Your contribution is under the [Apache License 2.0](LICENSE),** as the repository is. You keep your copyright. There is no other agreement to sign.
- **If something in it is not yours,** say in the pull request where it is from and under which license, and add it to [NOTICE](NOTICE). This is also so
  for a configuration file or an example that you took from a project's documentation.
- **The Petasus name and logo** have [rules of their own](TRADEMARKS.md).

## Sign your commits off

Each commit ends with a line that says that you have the right to send it:

```
Signed-off-by: Your Name <you@example.com>
```

`git commit -s` writes it, and `git rebase --signoff main` adds it to the commits of your branch. With it you agree to the
[Developer Certificate of Origin 1.1](https://developercertificate.org/): in short, that you wrote the change or may pass it on under this license,
and that the change and your name stay public. Use a name and an address that you are willing to publish.

CI checks this, and we do not merge a pull request from outside the project without it. `make check-signoff` checks it on your machine.
