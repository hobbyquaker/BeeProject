<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/static/brand/logo-wordmark-dark.svg">
    <img src="web/static/brand/logo-wordmark.svg" alt="BeeProject" width="320">
  </picture>
</p>

**Less buzz. More done.** BeeProject is a small project management tool for private life: renovating the
bathroom, the garden, a hobby, planning a wedding. Tasks with subtasks and dependencies, a board, a list that
says what to do next, and the things that come with real projects at home: shopping lists, decisions to make,
tradespeople and venues to book, a wiki for everything one keeps looking for, and an optional AI assistant that
knows the projects.

It is made for a household or a few friends, not for a company: no sprints, no story points, no time tracking.
One Go binary with the web interface inside, one SQLite file, sign-in through your own identity provider (OIDC).
The interface speaks German and English, in a light and a dark theme, and has its own layout for the phone.

**New to this kind of tool?** The [illustrated guide](docs/guide/en/README.md) ([auf Deutsch](docs/guide/de/README.md)) is short; in the app it is under "Help".

> **State:** one household's tool, in daily use there and shared as it is. Tested in Chromium and Firefox,
> and used in Safari on an iPhone. See [CHANGELOG.md](CHANGELOG.md) and
> [Known limits](docs/deployment.md#known-limits).

![The board of a bathroom renovation](docs/screenshots/board.png)

## What it does

| | |
|---|---|
| ![Up next](docs/screenshots/todo.png) **Up next.** What to do now, ranked by priority and by what holds up other work. Tasks that wait for something, or for a tradesperson, are listed apart with what they wait for. | ![Timeline](docs/screenshots/timeline.png) **Timeline.** Bars from the planned or actual start to the due date, with the dependencies and the day it is all for. |
| ![A task](docs/screenshots/task.png) **Tasks.** Description and comments in markdown, written in an editor that shows the text as it looks (or as source, for those who like it), with pictures by drag and drop. Subtasks, dependencies, files, history. | ![Shopping](docs/screenshots/shopping.png) **Shopping.** What to buy for which task, with link, quantity and price, ordered by what is needed next, and what it all costs. |
| ![Deciding](docs/screenshots/decisions.png) **Decisions.** Questions with options and prices, collected on the tasks and gone through one by one when there is time. | ![Wiki](docs/screenshots/wiki.png) **Wiki.** One wiki for the household: pages in a tree, versioned with git inside the binary, with history, search and an optional mirror to a git remote. |
| ![Service providers](docs/screenshots/providers.png) **Bookings.** Service providers as an address book; per task the way from asking for a quote to the appointment and the payments, deposit included; what to do next about them and the project's costs at a glance. | ![Dependencies](docs/screenshots/graph.png) **Dependencies.** What waits for what, for the whole project or for one task and its steps, where the order is drawn from card to card. |
| ![Dark theme](docs/screenshots/board-dark.png) **Light and dark,** German and English. | <img src="docs/screenshots/phone-todo.png" alt="On the phone" width="200"> <img src="docs/screenshots/phone-board.png" alt="The board on the phone" width="200"> **On the phone.** The same data in a layout made for one hand, installable to the home screen. |

Also: several projects with the roles owner, member and viewer, subtasks listed on the board's cards, live updates
in every open browser, a command palette (Ctrl+K), notifications in the app, on the phone and bundled by e-mail, profile pictures,
and an assistant in a side panel that answers questions about the projects and proposes changes as cards to apply
and undo ([docs/assistant.md](docs/assistant.md); off until an admin enters a provider and a key). The full list
is in [docs/overview.md](docs/overview.md).

## Try it

With Docker, on your own machine:

```sh
docker volume create beeproject-data
docker run --rm -v beeproject-data:/data ghcr.io/hobbyquaker/beeproject:latest seed    # optional: demo data
docker run -d --name beeproject -p 127.0.0.1:8080:8080 -v beeproject-data:/data \
  -e BEE_DEV_AUTH=true ghcr.io/hobbyquaker/beeproject:latest
```

Open <http://localhost:8080>. This runs with the **development sign-in**: any name and e-mail address signs in,
without a password, which is why the port is bound to localhost. With the demo data, the sign-in page offers its
three people (Olga, Jonas and Pia). For real use, set up OIDC as described below.

The same with compose, building the image from the source instead: `cp compose.example.yml compose.yml`,
`docker compose build`, `docker compose run --rm beeproject seed`, `docker compose up -d`.

The image is built for `linux/amd64` and `linux/arm64`; tags are the version (`1.3.0`), the minor line (`1.3`) and
`latest`. The [releases](https://github.com/hobbyquaker/BeeProject/releases) also have the plain Linux binaries.

From the source (Go 1.27 and Node 24 or newer):

```sh
make build                                   # bin/beeproject, with the web interface inside
BEE_DATA_DIR=./data bin/beeproject seed      # optional: demo data, only into an empty instance
BEE_DEV_AUTH=true bin/beeproject             # http://localhost:8080
```

`beeproject seed` creates three projects (a bathroom renovation, a garden, a wedding), a few wiki pages and three
users with pictures; `--large` adds a project with a few hundred tasks. It refuses to touch a database that
already has projects.

## Configuration

Everything is read from the environment ([.env.example](.env.example) has the full list with comments).

| Variable | Default | Meaning |
|---|---|---|
| `BEE_LISTEN` | `:8080` | listen address |
| `BEE_DATA_DIR` | `./data` | the database `beeproject.db`, `uploads/` and `wiki/`. Back up this directory. |
| `BEE_BASE_URL` | `http://localhost:8080` | the public address, without a path. Used for the OIDC redirect and the origin check; `https` makes the cookies `Secure`. |
| `BEE_OIDC_ISSUER`, `BEE_OIDC_CLIENT_ID`, `BEE_OIDC_CLIENT_SECRET` | – | the sign-in, see below |
| `BEE_OIDC_SCOPES` | `openid profile email` | |
| `BEE_DEV_AUTH` | `false` | the development sign-in: anyone signs in as anyone. Never on an instance others can reach. |
| `BEE_MAX_UPLOAD_MB` | `25` | size limit per uploaded file |
| `BEE_ADMINS` | – | e-mail addresses of the admins, who set up the assistant; without any it stays off |
| `BEE_SMTP_HOST`, `BEE_SMTP_PORT`, `BEE_SMTP_FROM`, … | – | e-mail notifications and the summary; see [docs/deployment.md](docs/deployment.md#e-mail) |
| `BEE_SOURCE_URL` | – | the address of the source of the running version, a link in the account menu; see [Licence](#licence) |
| `BEE_WIKI_REMOTE_URL`, `BEE_WIKI_REMOTE_TOKEN`, `BEE_WIKI_REMOTE_SSH_KEY` | – | mirror the wiki to a git repository (push only) |

The server's time zone decides what "today" is (`TZ` in a container). `GET /healthz` answers without a session,
for a reverse proxy or monitoring; `beeproject healthcheck` asks it from inside a container.

## Sign-in

BeeProject has no passwords of its own. People sign in through an OpenID Connect provider (Authentik, Keycloak,
Authelia, …); **who may sign in is decided there**. A user is created at the first sign-in, and every user may create
projects and is invited to others by their owners. A session lasts 30 days, then the provider is asked again; "Sign out
everywhere" in the account menu ends all of one's own sessions at once.

At the provider, create a **confidential** client with the redirect URI `<BEE_BASE_URL>/auth/callback` and the scopes
`openid profile email`, then set:

```sh
BEE_BASE_URL=https://bee.example.org
BEE_OIDC_ISSUER=https://auth.example.org/application/o/beeproject/
BEE_OIDC_CLIENT_ID=…
BEE_OIDC_CLIENT_SECRET=…
```

The issuer is the address whose `/.well-known/openid-configuration` describes the provider, written exactly as that
document reports it.

The provider must sign its ID tokens with a key (RS256), not with the client secret. Step by step for Authentik,
and what the issuer looks like for Keycloak and Authelia: [docs/deployment.md](docs/deployment.md#sign-in-openid-connect).

If a sign-in fails, the login page names the reason, and the server's log has the details (`sign-in failed`).

## Running it for real

[docs/deployment.md](docs/deployment.md) has the whole of it: the container and the plain binary with systemd, the
reverse proxy, OIDC, e-mail, the assistant, backups and the wiki mirror. In short:

- Put a reverse proxy with TLS in front and pass the `Host` header on. The event stream `/api/v1/events` must not
  be buffered and needs a long read timeout; uploads need a body limit above `BEE_MAX_UPLOAD_MB`. A complete nginx
  site is in [examples/nginx](examples/nginx/beeproject.conf).
- The application sends its security headers itself, a Content-Security-Policy included; the proxy only adds
  `Strict-Transport-Security`.
- Back up the data directory. [examples/beeproject-backup](examples/beeproject-backup) takes a consistent copy
  while the server runs.
- **Only for people who trust each other:** what somebody with an account could do to the others is listed in
  [Known limits](docs/deployment.md#known-limits). Do not open an instance to strangers.

Updating is replacing the image (or the binary): the database is migrated at the start. Take a backup first; an
older version does not undo the migrations of a newer one.

## Development

```sh
make dev      # backend with the development sign-in on :8080, vite on :5173 with hot reload
make check    # the gate: gofmt, go vet, Go tests with the race detector; type check, lint, unit tests, build
make e2e      # end-to-end tests in Chromium against the built binary with the demo data (before a release);
              # E2E_BROWSER=firefox, webkit or all for the other browsers
make seed     # demo data into ./data
```

- [docs/api.md](docs/api.md): the architecture and the contract between backend and frontend.
- [docs/overview.md](docs/overview.md): the features; [docs/assistant.md](docs/assistant.md): how the assistant
  works and what keeps it safe.
- The screenshots above are taken from the demo data by [e2e/screenshots.mjs](e2e/screenshots.mjs);
  the pictures of the guide are made by `make guide` ([e2e/guide](e2e/guide/make.mjs)).
- [CONTRIBUTING.md](CONTRIBUTING.md): how this repository relates to the development, and how to report a problem.
  Security problems: [SECURITY.md](SECURITY.md).

## Licence

BeeProject is free software under the **GNU Affero General Public License, version 3 only** (`AGPL-3.0-only`); the
full text is in [LICENSE](LICENSE). In short: use it, change it and pass it on, under the same licence. Whoever runs
a modified version for others has to offer them its source code; `BEE_SOURCE_URL` puts the link into the account menu.

What is built into the binary and the web interface keeps its own licence. All of these can be combined with the AGPL 3.0:

| Part | Licence |
|---|---|
| Go standard library, `golang.org/x/*` | BSD-3-Clause |
| SQLite; `modernc.org/sqlite` and `modernc.org/libc` (SQLite in Go) | public domain; BSD-3-Clause, with parts of musl under MIT |
| go-git, go-billy, go-oidc, go-jose | Apache-2.0 |
| Svelte and SvelteKit, Bits UI, Floating UI, ProseMirror, markdown-it, dagre, Tailwind CSS | MIT |
| Lucide (icons) | ISC |
| highlight.js, jsdiff | BSD-3-Clause |
| DOMPurify | MPL-2.0 or Apache-2.0, used here under Apache-2.0 |
| `@internationalized/date` | Apache-2.0 |
| Figtree and JetBrains Mono (fonts, shipped with the interface) | SIL Open Font License 1.1 |
| Baloo 2 (the lettering of the logo, as outlines; the font itself is not shipped) | SIL Open Font License 1.1 |

The remaining indirect dependencies are under MIT, ISC, BSD or Apache-2.0 as well. The copyright notices and licence
texts of everything that is built in go along with each copy: in the app under "Licences" (account menu, on the phone
"More"), at `/licenses.txt`, with `beeproject licenses`, and in the image under `/usr/share/licenses/beeproject/`. They are
in [internal/licenses](internal/licenses/THIRD-PARTY-LICENSES.txt), generated by `make licenses`. After a dependency changed,
run it and commit the result; `make check` fails otherwise, and also when a new dependency has no licence file or a
licence that is not on the list of allowed ones.
