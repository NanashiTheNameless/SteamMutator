# Security policy

This policy is for Steam Mutator, the Unofficial NamelessNanashi Fork. Do not report
problems with it to the original developer or to Valve.

## Supported versions

Only the latest build in the
[Nightly-Rolling](https://github.com/NanashiTheNameless/SteamMutator/releases/tag/Nightly-Rolling)
release is supported. There are no fixes for older builds.

## Report a vulnerability

**Do not open a public issue or pull request for security problems.** Use the
[private report form](https://github.com/NanashiTheNameless/SteamMutator/security/advisories/new)
instead, which only the maintainer can see.

Please include:

- What an attacker can do, and what they need for it
- Steps to reproduce it
- The output of `steammutator --version` and your SteamOS version

This is a hobby project, so there is no guaranteed response time and no bounty.
You are credited in the published advisory, unless you do not want that.

## What to report

For example:

- Ways for other users or programs without `root` permissions to gain them through
  the toolkit
- Ways to make the installer or automatic updates install something else than the
  published build
- Problems with the workflows that build and publish it
- Shipped scripts that download code insecurely or weaken the system in ways that
  they do not mention

Report vulnerabilities in SteamOS, or in software that a script installs, to their
own developers.

## What you should know

- The toolkit and all enabled scripts run as `root`. Read scripts before you enable
  them, especially ones from other people.
- Submitted scripts are scanned automatically, but this only finds obvious problems.
  Do not run scripts from issues or open pull requests that you do not understand.
- It updates itself to the latest code whenever you start it. Use `--no-update` to
  skip that once.
- Downloads use HTTPS and are compared with a checksum from the same release. This
  detects damaged files, but does not protect you if the GitHub account or
  repository is compromised. Builds are not signed.
