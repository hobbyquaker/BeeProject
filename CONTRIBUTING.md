# Contributing

BeeProject is one household's project tool, shared as it is. This page says how this repository relates to its
development, so that you know what to expect.

## How this repository works

- **The development happens elsewhere.** The maintainer works in a private repository. This repository gets **one commit per released version**: a snapshot of the source that the version was built
  from. That is why there are no feature branches here and the history is short.
- **A version tag publishes a release:** the container image `ghcr.io/hobbyquaker/beeproject` for amd64 and arm64,
  and a [release](https://github.com/hobbyquaker/BeeProject/releases) with the Linux binaries, their checksums and
  the section of [CHANGELOG.md](CHANGELOG.md).

## Problems and ideas

**Issues are welcome**: something that does not work, something that is unclear in the documents, an idea. Please
say which version you run (`beeproject --version`), how it runs (container or binary, which
identity provider, which reverse proxy), and what you did, expected and saw. The server's log usually has the
reason (`docker logs`, `journalctl -u beeproject`); remove names and addresses before you paste it.

Please do not expect a quick answer or a promise. BeeProject is made for private projects of a household:
renovations, hobbies, celebrations. Things that only a company needs (sprints, time tracking, tenants) will most
likely stay out.

**Security problems** do not belong into an issue: see [SECURITY.md](SECURITY.md).

## Changes

Pull requests are read, and a good one is taken over gladly. Because every release replaces this repository's tree
with a new snapshot, **a pull request is not merged here**: the change is carried over into the development
repository, credited in the changelog, and arrives with the next version.
For anything larger than a fix, open an issue first; that saves work on both sides.

A change should pass what every release has to pass:

```sh
make check    # gofmt, go vet, Go tests with the race detector; type check, lint, unit tests, build, licence notices
make e2e      # end-to-end tests in Chromium against the built binary with the demo data
```

Go 1.27 and Node 24 or newer. `make dev` runs the backend with the development sign-in and the frontend with hot
reload; `make seed` fills an empty data directory with demo data. [docs/api.md](docs/api.md) is the contract
between backend and frontend: a change of the API changes that file too. Every string a person sees exists in
German and English. After a change of the dependencies, run `make licenses` and commit the result.

By sending a change you agree that it is published under the project's licence, the
[GNU Affero General Public License, version 3 only](LICENSE).
