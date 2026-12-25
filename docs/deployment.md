# Running BeeProject

BeeProject is one static binary with the web interface inside. It keeps everything in one data directory and is
configured through environment variables. This document describes how to run it for real: as a container or as a
service, behind a reverse proxy, with sign-in through your identity provider, e-mail, backups and the wiki mirror,
and what it does **not** protect against.

The names used below are examples: `bee.example.org` for the instance, `auth.example.org` for the identity provider.

## The shape

```
browser ──https──▶ reverse proxy :443 ──http──▶ beeproject :8080 ──▶ data directory
                   (TLS)                                              beeproject.db (SQLite, WAL)
                                                                      uploads/  wiki/  assistant.json
```

- **One process, one directory.** `BEE_DATA_DIR` holds the database `beeproject.db`, the uploaded files in
  `uploads/`, the wiki as a bare git repository in `wiki/`, and, once the assistant is set up, `assistant.json`.
- **Sign-in only through OpenID Connect.** BeeProject has no passwords of its own.
- **TLS is the reverse proxy's job.** With an `https` address in `BEE_BASE_URL` the cookies are `Secure`.
- **The server's time zone decides what "today" is** (due dates, the summary): set `TZ` in a container, or the
  host's time zone.
- `GET /healthz` answers `{"status":"ok"}` without a session, for the proxy and for monitoring.

## As a container

The image is published for `linux/amd64` and `linux/arm64`:

```sh
docker pull ghcr.io/hobbyquaker/beeproject:latest      # or a version: :1.2.0, :1.2
```

It contains nothing but the binary (no shell), runs as the unprivileged user 65532, keeps its data in the volume
`/data` and brings a health check. A compose file for real use:

```yaml
services:
  beeproject:
    image: ghcr.io/hobbyquaker/beeproject:1.1
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080"          # only the reverse proxy on the same host reaches it
    environment:
      TZ: Europe/Berlin
      BEE_BASE_URL: https://bee.example.org
      BEE_OIDC_ISSUER: https://auth.example.org/application/o/beeproject/
      BEE_OIDC_CLIENT_ID: "…"
      BEE_OIDC_CLIENT_SECRET: "…"
      # BEE_ADMINS: you@example.org    # who may set up the assistant
    volumes:
      - beeproject-data:/data
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]

volumes:
  beeproject-data:
```

[`compose.example.yml`](../compose.example.yml) is the same for a first try on your own machine, with the
development sign-in instead of OIDC. Every variable is explained in [`.env.example`](../.env.example).

**Updating** is pulling a newer image and starting it: the database is migrated at the start. Take a backup first;
an older version does not undo the migrations of a newer one.

## As a service on a Linux host

The release page has the binaries `beeproject-linux-amd64` and `beeproject-linux-arm64` with their checksums
(`SHA256SUMS`); `make build` makes one from the source. A set-up that has proved itself:

```sh
useradd --system --home-dir /var/lib/beeproject --shell /usr/sbin/nologin beeproject
install -d -o beeproject -g beeproject -m 750 /var/lib/beeproject
install -D -m 755 beeproject-linux-amd64 /opt/beeproject/beeproject
install -D -m 600 .env.example /etc/beeproject/beeproject.env        # then edit it
install -m 644 examples/systemd/beeproject.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now beeproject
```

In the env file set `BEE_LISTEN=127.0.0.1:8080`, `BEE_DATA_DIR=/var/lib/beeproject`, `BEE_BASE_URL` and the OIDC
values (plain `KEY=value` lines). The [unit](../examples/systemd/beeproject.service) runs the server as its own
user, lets it write only to the data directory and takes all capabilities away. Without a way to sign in the binary
refuses to start and says so in the log (`journalctl -u beeproject`).

**Updating:** keep the running binary as a copy, replace it, restart, look at `/healthz`. If the new one does not
come up, put the copy back. If the older binary does not work with a database the newer one has migrated, also
restore the backup you took before.

## The reverse proxy

Any proxy that ends TLS will do. Four things matter:

1. **Pass the `Host` header on** (and do not rewrite the path: BeeProject is served from the root of its host).
   Changes are only accepted from the origin in `BEE_BASE_URL`.
2. **The event stream `/api/v1/events` must not be buffered** and needs a long read timeout: it is one long-lived
   response (server-sent events) with a heartbeat every 25 seconds. A buffering proxy makes live updates arrive
   late or never.
3. **Uploads need a body limit above `BEE_MAX_UPLOAD_MB`** (25 by default, per file; the multipart envelope needs
   a little more). Raise both together.
4. **The path under `/calendar/` is a secret**: `/calendar/{token}.ics` is a person's calendar subscription, and whoever has
   the address can read it. Keep these requests out of the proxy's access log (BeeProject's own log leaves the token
   out), do not cache them, and if the proxy asks for a sign-in of its own, let this path through: a calendar program
   cannot sign in. A phone fetches it itself, so it is enough that the phone reaches the instance, at home or through a
   VPN, with a certificate the phone trusts. Google Calendar fetches it from Google's servers and needs an instance that
   is reachable from the internet.

BeeProject sends its security headers itself, a `Content-Security-Policy` included (scripts and style sheets only
from the instance, pictures from anywhere, because markdown may embed external images). The proxy only adds
`Strict-Transport-Security`; do not add a second policy there, the browser would apply both.

**nginx:** a complete site is in [`examples/nginx/beeproject.conf`](../examples/nginx/beeproject.conf). Its core:

```nginx
client_max_body_size 26m;
proxy_http_version 1.1;
proxy_set_header Connection "";
proxy_set_header Host $host;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto $scheme;
proxy_request_buffering off;

location / {
	proxy_pass http://127.0.0.1:8080;
}
location ^~ /calendar/ {
	proxy_pass http://127.0.0.1:8080;
	access_log off;
}
location = /api/v1/events {
	proxy_pass http://127.0.0.1:8080;
	proxy_buffering off;
	proxy_cache off;
	proxy_read_timeout 1h;
	gzip off;
}
```

**Caddy** needs no more than this; it streams responses of the type `text/event-stream` unbuffered by itself:

```
bee.example.org {
	request_body {
		max_size 26MB
	}
	reverse_proxy 127.0.0.1:8080
}
```

(Tested with nginx. Caddy, Traefik and others follow the same rules but have not been tried.)

## Sign-in (OpenID Connect)

People sign in through an OpenID Connect provider (Authentik, Keycloak, Authelia, Zitadel, …). **Who may sign in is
decided there**; BeeProject creates a user at the first sign-in and checks nothing on top. Every user may create
projects and is invited to others by their owners.

At the provider, create a **confidential** client (authorization code flow) with

- the redirect URI `https://bee.example.org/auth/callback`,
- the scopes `openid profile email`,
- **a signing key (RS256 or another asymmetric algorithm).** ID tokens signed with the client secret (HS256) are
  refused; the login page then says that the provider signs with a shared secret.

Then set:

```sh
BEE_BASE_URL=https://bee.example.org
BEE_OIDC_ISSUER=https://auth.example.org/application/o/beeproject/
BEE_OIDC_CLIENT_ID=…
BEE_OIDC_CLIENT_SECRET=…
```

The issuer is the address whose `/.well-known/openid-configuration` describes the provider, written **exactly** as
that document reports it (`issuer`), trailing slash included or not.

| Provider | Issuer looks like |
|---|---|
| Authentik | `https://auth.example.org/application/o/<application slug>/` (with the trailing slash) |
| Keycloak | `https://auth.example.org/realms/<realm>` |
| Authelia | `https://auth.example.org` |

**Authentik**, step by step (the provider BeeProject is used with; the others are untested but standard):

1. *Applications → Providers → Create → OAuth2/OpenID Provider*: client type **confidential**, redirect URI
   `https://bee.example.org/auth/callback` (strict), the default scope mappings for `openid`, `profile`, `email`.
2. **Select a signing key** on the provider (for example "authentik Self-signed Certificate"). Without one
   Authentik signs with the client secret, which BeeProject refuses (`/login?error=oidc_signing_key`; the log says
   `unexpected signature algorithm "HS256"`).
3. *Applications → Applications → Create* with this provider. The application's policy and group bindings decide
   who gets in.
4. Optional, profile pictures: BeeProject shows the `picture` claim until a user uploads a picture of their own.
   Authentik's `profile` scope sends the user's avatar as `picture`; what that is, is set under
   *System → Settings → Avatars*.

If the provider's certificate comes from a private CA, the host (or the image) must trust it: for the binary, add
the CA to the system's trust store; for the container, mount a bundle and point `SSL_CERT_FILE` at it.

If a sign-in fails, the login page names the reason and the log has the details (`sign-in failed`).

**Sessions and removing somebody:** a session ends 30 days after the sign-in, whatever its use; the browser then
goes through the provider again. So somebody whose access is taken away at the provider can keep working in
browsers that are still signed in for at most 30 days. To end their sessions at once, delete them:

```sh
sqlite3 /var/lib/beeproject/beeproject.db \
  "PRAGMA busy_timeout=5000; DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE email = 'somebody@example.org');
   DELETE FROM push_subscriptions WHERE user_id IN (SELECT id FROM users WHERE email = 'somebody@example.org')"
```

The second line ends the notifications on their phone: those go on for up to 60 days after the app was last opened there
while signed in, also when the session is over. Taking somebody out of the projects ends them at once, too.

"Sign out everywhere" in the account menu does the same for oneself, for example after losing a phone. Updating
BeeProject ends no session.

**Never set `BEE_DEV_AUTH=true` on an instance others can reach:** it lets anyone sign in as anyone.

## E-mail

Optional: notifications bundled per person, and a daily or weekly summary for those who want one.

```sh
BEE_SMTP_HOST=mail.example.org
BEE_SMTP_PORT=25
BEE_SMTP_FROM=BeeProject <bee@example.org>     # an address the server accepts as sender
BEE_DEFAULT_LOCALE=de                          # for people who have not opened the settings yet
BEE_DEFAULT_TIMEZONE=Europe/Berlin
#BEE_SMTP_TLS=        # unset: STARTTLS if offered; starttls: required; tls: port 465; none: never
#BEE_SMTP_USERNAME=   # only if the server asks for a sign-in; never sent without encryption
#BEE_SMTP_PASSWORD=
```

Try the server before relying on it, with the same environment as the service:

```sh
beeproject test-mail you@example.org
docker compose run --rm beeproject test-mail you@example.org      # in a container
```

It prints that the server took the message, or what it answered: typically a certificate that is not trusted
(BeeProject never falls back to an unencrypted connection when STARTTLS is offered and fails), or the server
refusing the sender or the recipient. After a restart the log's start line says `mail=true`, and "Send a test
e-mail" in a user's settings does the same test from the interface.

Without `BEE_SMTP_HOST` nothing is sent and nothing is collected for later. The queue is in the database: a restart
loses nothing and repeats nothing. Its log lines begin with `mail:`; a message the server does not take is tried
again for a day and then given up. `BEE_MAIL_TICK` and `BEE_MAIL_DELAY_UNIT` exist for tests only.

## Notifications on the phone

There is nothing to set up: everybody switches them on per device under *Your settings → Notifications*. It takes:

- **An `https` address** with a certificate the device trusts, in `BEE_BASE_URL` and in the browser. Over plain `http` browsers
  allow no notifications (except on `localhost`), and the settings say so.
- **On an iPhone or iPad the installed app**, from iOS 16.4 on: *Share → Add to Home Screen*, open it from there, then switch
  the notifications on. In a Safari tab Apple does not allow them. Android and desktop browsers do it in a tab as well.
- **Outgoing connections from the server** on port 443 to the push service of the browser: `*.push.apple.com` (Safari, and all
  browsers on iPhone and iPad), `fcm.googleapis.com` and `jmt17.google.com` (Chrome and its relatives),
  `updates.push.services.mozilla.com` (Firefox), `*.notify.windows.com` (Edge). Nothing has to reach the server from the
  internet: an instance that only the home network can open sends notifications to phones anywhere, but tapping one opens
  BeeProject only where it can be reached. If the server gets out only through a proxy, set `HTTPS_PROXY` (and `NO_PROXY` for the
  hosts it reaches directly, such as the identity provider); without a proxy, the server refuses to send to addresses in a
  local network.

"Send a test" shows whether it works; the log lines begin with `push:` and say what a push service answered.

What leaves the system: the task's name and what happened, encrypted for the one device, so the push service cannot read
it. It learns when a message goes to which device, how long it is, and the server's IP and `BEE_BASE_URL` (the contact address
that the standard asks for). On the phone the text is on the lock screen, unless the phone is set to hide it.

The server's key for the push services is in the database (`instance_secrets`), made at the first use, and so are the devices.
A backup has both, so after a restore the phones go on working; who switched notifications on after the backup does it once more. A
**copy** of the database that runs beside the original would send to the same phones: empty `push_subscriptions` in it first.

## The assistant

Optional, and off until an admin sets it up ([assistant.md](assistant.md)).

1. Name the admins and restart: `BEE_ADMINS=you@example.org` (several separated by commas): the e-mail address of
   the account as the sign-in delivers it. **Without `BEE_ADMINS` there is no admin, nobody can configure the
   assistant, and it stays invisible.** Admins also see the *Administration* page (the state of the mail
   server, version, addresses); the role gives nothing else. The provider must not let people change their
   own address to somebody else's; see *Known limits*.
2. The admin opens *Administration* in the account menu, section "Assistant", and enters a provider: Anthropic, OpenAI or OpenRouter with
   an API key, or the address of a server that speaks OpenAI's chat completions (Ollama, LM Studio …; plain `http`
   is accepted for addresses in the local network only). "Test connection" says what is wrong in words. The key is
   one for the whole household, and so is the optional daily token limit. With OpenRouter or a server of your own, say
   whether the model can look at pictures: only then can people attach pictures and files to their messages.
3. There the admin also decides what the assistant may do: write access (off, with confirmation, always), wiki
   access, web research (off by default; available with Anthropic, whose servers do the searching and reading:
   BeeProject itself never fetches anything from the web), shared notes and instructions. For web research there
   are three bounds: searches per answer, pages per answer, and how much of a page is read. What is read stays in
   the conversation and is paid for again with every further question, so these are what research costs.

The settings and the key live in `assistant.json` in the data directory, readable by the server's user only: not in
the database, not in the environment, not in the wiki. The page never gets the key back, and error texts and log
lines have it removed. What leaves the system: the conversation, and what the assistant reads through its tools for
the person asking, goes to the provider the admin chose, and so do pictures and files people attach to their messages
(photos without the place and time they were taken); nothing goes anywhere else. To switch the assistant off,
remove the provider there, or delete `assistant.json` and restart.

## The source link

BeeProject is licensed under the AGPL 3.0. Whoever runs a **modified** version for others has to offer those users
its source (section 13). `BEE_SOURCE_URL` is the address of the source of the version that is running; the account
menu then has a link "Source". There is no default, and the address must be one that the users can open.

## Backups

Back up the data directory. Copying a live SQLite file can give a broken copy; take a snapshot instead:

```sh
sqlite3 /var/lib/beeproject/beeproject.db "VACUUM INTO '/backup/beeproject.db'"
cp -a /var/lib/beeproject/uploads /var/lib/beeproject/wiki /backup/
cp -p /var/lib/beeproject/assistant.json /backup/ 2>/dev/null || true
```

[`examples/beeproject-backup`](../examples/beeproject-backup) does this while the server runs, checks the copy's
integrity, writes one archive and deletes archives older than 14 days; the
[timer](../examples/systemd/beeproject-backup.timer) runs it daily. For a container, stop it and copy the volume,
or run the same commands against the volume's directory with `sqlite3` from the host.

- `assistant.json` **holds the API key**, and the database the key for notifications and the addresses of the phones: keep the
  archives as private as the data directory.
- Archives on the same disk protect against a bad update or a mistake, not against losing the machine.

**Restore:** stop the server, move the old `beeproject.db*` (the `-wal` and `-shm` files must go with it),
`uploads`, `wiki` and `assistant.json` away, unpack the archive into the data directory, give the files back to the
server's user, start the server.

## The wiki mirror

The wiki is a git repository inside the data directory. With `BEE_WIKI_REMOTE_URL` and either
`BEE_WIKI_REMOTE_TOKEN` (https) or `BEE_WIKI_REMOTE_SSH_KEY` (ssh, the path of a private key without a passphrase)
every change is also pushed to a remote: a second copy, and a way to read the wiki elsewhere.

```sh
BEE_WIKI_REMOTE_URL=git@git.example.org:household/wiki.git
BEE_WIKI_REMOTE_SSH_KEY=/etc/beeproject/wiki_mirror_key
```

- Create the remote repository **empty** (no README, no licence file): the mirror pushes its own history and never
  overwrites commits it does not know.
- It is push only. BeeProject never pulls; what is changed on the remote does not come back.
- With ssh, the host key is stored in `wiki_known_hosts` in the data directory at the first contact and checked
  from then on. With https, the host must trust the remote's certificate.
- Everything ever uploaded to the wiki is in the history and goes to the mirror: choose who can read the remote.
- Restore the wiki from the mirror: stop the server, move the old `wiki` directory away,
  `git clone --bare <remote> <data dir>/wiki`, give it to the server's user, start the server.

## Not tested, and shared as it is

BeeProject is one household's tool. It runs every day behind nginx with Authentik on Debian, and it is tested in
Chromium and Firefox and used in Safari on an iPhone. **Not tried:** other identity providers or
proxies than the ones named as tried above, and instances with many users.

## Known limits

BeeProject is made for a household or a few friends: people who trust each other. Roles keep projects apart and
prevent accidents, and nobody without a sign-in gets in. But there is no protection against a **signed-in** person who
means harm, and the points below are known and left as they are. Do not give people an account whom you
would not give a key to the house, and do not open an instance to strangers without solving these first.

**What somebody with an account can do to others**

- **Reach into a project they may only read:** a viewer of project B who is a member of project A can enter a task of B as
  the blocker of a task of A. In B that task gets an entry in its history ("holds up A-12"), counts one more task it holds
  up, and moves up in "Up next" when the waiting task is urgent. Nothing in B can be edited or deleted this way, and
  nothing is shown that they could not see before.
- **Appear in the wiki's history as somebody else:** a version of a page is shown as written by the user whose e-mail
  address it carries, and BeeProject believes the address the identity provider sends, verified or not. Who can change
  their address there to somebody else's appears as that person in the wiki's history. Only the display is affected:
  accounts are told apart by the provider's user id, not by the address.
- **Become an admin of the assistant:** admins are named by e-mail address (`BEE_ADMINS`), and BeeProject believes
  the address the identity provider sends, verified or not (as for the wiki above). Who can change their address
  there to an admin's becomes one: they can then change the assistant's settings and spend the household's API key
  (within the daily limit, if one is set). They cannot read the key, and they cannot move it to a server of their
  own: a stored key is dropped when its provider's address changes. Honouring `email_verified` would need the flag
  stored with the account (a database change).
- **Learn that a service provider is in use:** deleting one is refused while bookings use it, also when those are in
  projects the person cannot see. It does not say who or where.

**What somebody with an account can use up**

- **Disk space:** there are no quotas. The number of tasks, comments, shopping items, decisions, service providers and
  uploads is unlimited; only the size of one file is (`BEE_MAX_UPLOAD_MB`). A file uploaded to the wiki stays in the git
  history for good, also after it is removed from the page, and goes to the mirror.
- **Memory:** a wiki upload is held in memory whole while it is stored, more than once, and several at the same time add
  up. A profile picture (up to 10 MB) is held in memory too, and decoding a large one takes about 130 MB for a moment.
  A photo attached to a message to the assistant is decoded as well, one at a time: a large one (up to 50 megapixels) takes a few
  hundred MB for a moment. Every question of a conversation loads the files attached to it (at most 30 MB) for its request.
  On a host with little memory that can end the service; systemd starts it again.
- **Time:** saving two very long versions of a wiki page with a great many short lines over each other can block the
  wiki for some seconds. The search looks through all descriptions, so very many and very long ones make it slow.
- **Odd requests:** lists of ids in a request (labels of a task, the order of columns or of options) and the length of a
  project's description are bounded only by the size of a request (1 MB). An absurdly long list probably ends in an
  internal error instead of a clean refusal.
