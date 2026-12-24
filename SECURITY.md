# Security

## Reporting a problem

Please report a vulnerability **privately**, through GitHub's private vulnerability reporting:
[Report a vulnerability](https://github.com/hobbyquaker/BeeProject/security/advisories/new) (the "Security" tab of
the repository). Do not open a public issue for it.

Say which version it is about, what somebody can do that they should not be able to do, and how to reproduce it.
BeeProject is maintained by one person in their spare time: you will get an answer, but not within a guaranteed
time. A fix comes with the next version and is named in the changelog; you are credited if you wish.

## Supported versions

Only the newest version gets fixes.

## What BeeProject does and does not protect against

BeeProject is made for a household or a few friends: people who trust each other. Nobody without a sign-in gets
in, and roles keep projects apart. It is **not** hardened against a signed-in person who means harm; what such a
person can do is listed in [docs/deployment.md, Known limits](docs/deployment.md#known-limits). Those points are
known and are not vulnerabilities in the sense of this page. What is one: anything that somebody **without** an
account can do or read, anything that lets a signed-in person read or change what the limits do not name, and
anything that lets content (a comment, a wiki page, an uploaded file, a web page the assistant read) run code or
act on a person's behalf.
