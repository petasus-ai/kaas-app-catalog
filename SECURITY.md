# Security

## Report a vulnerability

**Do not open a public issue for a vulnerability that has no fix yet.** Report it in private: on the page of this repository on GitHub, open
**Security**, then **Report a vulnerability**. Only the maintainers and you can read it.
([How this works](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability))

If you do not find the button, open an issue that asks for a private way to reach us, and write nothing about the vulnerability in it.

Please say:

- which app, stack template or file it is in, and its version;
- what an attacker can do with it, and what they need for that;
- how to see it, step by step;
- whether others know of it already.

Leave out passwords, keys and the data of real users.

## What to report here, and what elsewhere

| Where the vulnerability is | Where to report it |
|---|---|
| A chart or stack template of this repository: a password that can be guessed, a right that is too wide, a port that is open to all | Here |
| The tool that puts the catalog into a cluster, or an image that we build (`images/`) | Here |
| The software that an app installs, or its official image | To its makers, as their project asks |
| A published chart of others in `charts/<chart>/charts` | To its makers. Here too, if our changes to it are the cause |

**If the makers have published a fix and the catalog does not have it yet,** it is no secret: open an issue or a pull request.

## What happens then

1. We read the report, try to repeat it, and tell you what we found.
2. We fix it in the next release of the catalog. [Patches](docs/maintaining/patches.md) has the deadlines that we set ourselves, by severity.
3. We publish an advisory on GitHub with the release, and name you in it if you wish. Please publish nothing before that.

Fixes go into the newest release only. An older one gets them by an upgrade.
