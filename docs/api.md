# BeeProject – architecture and API contract (1.0)

This file is the contract between backend and frontend. If an implementation needs to
deviate, change this file in the same change and say so.

## Layout

```
cmd/beeproject/        main package (flags/env, wiring, graceful shutdown)
internal/config/       env config
internal/db/           SQLite open, embedded migrations (internal/db/migrations/*.sql)
internal/auth/         OIDC login, sessions, middleware, dev login
internal/httpx/        JSON helpers, error type, request decoding
internal/events/       in-process pub/sub hub for SSE
internal/api/          HTTP handlers, one file per resource
internal/store/        SQL access, one file per resource
internal/wiki/         the wiki's git repository (go-git), its index, the mirror
internal/ical/         writes the calendar feed (RFC 5545)
internal/todo/         ranking logic for the todo view (pure functions, unit tested)
web/                   SvelteKit app (Svelte 5, TypeScript, Tailwind), adapter-static SPA
web/embed.go           package web: go:embed of web/build under the build tag `webembed` (owned by backend;
                       without the tag, embed_placeholder.go: no frontend, a placeholder page)
docs/                  this contract
```

- Go module: `github.com/hobbyquaker/BeeProject`. SQLite driver: `modernc.org/sqlite` (no CGO).
- Single binary serves `/api/v1/*`, `/auth/*` and the SPA (fallback to `index.html` for unknown non-API paths).
  `GET /healthz` → `{"status": "ok"}` without a session (for the reverse proxy and monitoring).
  `GET /licenses.txt` → the licence and the third-party notices as plain text, without a session.
  `GET /guide/{language}/{page}.md` and `/guide/{language}/img/{picture}.webp` → the illustrated guide (`docs/guide`), without a session.
  `GET /calendar/{token}.ics` → a person's calendar, without a session: the token is the authority (*Calendar*).
- Dev: backend on `:8080`, `vite dev` on `:5173` proxying `/api`, `/auth`, `/calendar` and `/guide` to `:8080`.

## Configuration (environment)

| Variable | Default | Meaning |
|---|---|---|
| `BEE_LISTEN` | `:8080` | listen address |
| `BEE_DATA_DIR` | `./data` | holds `beeproject.db` (with the profile pictures in it), `uploads/` and `wiki/` (a bare git repository) |
| `BEE_BASE_URL` | `http://localhost:8080` | public URL (OIDC redirect, cookies `Secure` if https, absolute `og:image` and `og:url` in the served page) |
| `BEE_OIDC_ISSUER` | – | issuer URL (discovery) |
| `BEE_OIDC_CLIENT_ID` | – | |
| `BEE_OIDC_CLIENT_SECRET` | – | |
| `BEE_OIDC_SCOPES` | `openid profile email` | |
| `BEE_DEV_AUTH` | `false` | enables `POST /auth/dev-login`; for local development only, logs a loud warning |
| `BEE_MAX_UPLOAD_MB` | `25` | per file |
| `BEE_ADMINS` | – | e-mail addresses of the instance's admins, separated by commas, compared without regard to case with the address of the signed-in account. Admins set up the assistant (see *Assistant*) and see the administration page (see *Administration*); nothing else depends on the role. Without it there is no admin, nobody can configure the assistant and it stays off |
| `BEE_DEV_FAKE_LLM` | `false` | tests only, needs `BEE_DEV_AUTH`: mounts a scripted language model at `/dev/fake-llm/` (see *Assistant*, the fake provider) |
| `BEE_DEV_PUSH_ORIGIN` | – | tests only, needs `BEE_DEV_AUTH`: the origin of one more push service, which may be on this machine (see *Notifications on the phone*) |
| `BEE_SOURCE_URL` | – | where the source of the running version is (http or https); shown as "Source" in the account menu, no link without it |
| `BEE_SMTP_HOST`, `BEE_SMTP_PORT`, `BEE_SMTP_FROM`, `BEE_SMTP_USERNAME`, `BEE_SMTP_PASSWORD`, `BEE_SMTP_TLS` | – | the mail server for notifications and summaries; without a host no mail is sent (see *Watching, e-mail and the summary*) |
| `BEE_DEFAULT_LOCALE`, `BEE_DEFAULT_TIMEZONE` | `en`, `UTC` | language (`de`, `en`) and time zone (IANA name) of e-mails to users who have not chosen theirs |
| `BEE_WIKI_REMOTE_URL` | – | git remote the wiki repository is mirrored to (push only) |
| `BEE_WIKI_REMOTE_TOKEN` / `BEE_WIKI_REMOTE_SSH_KEY` | – | credentials for the mirror: a token for https, or the path of a private key without passphrase for ssh (the host key is remembered in `wiki_known_hosts` in the data directory at the first contact) |

## Auth

- `GET /auth/login?return_to=/path` → redirect to the IdP (authorization code flow with PKCE, state and nonce).
- `GET /auth/callback` → verifies the ID token, upserts the user by (issuer, sub), creates a session, redirects to `return_to` (same-origin paths only).
  A failed sign-in (also from `/auth/login`) redirects to `/login?error=<code>` with one of `oidc_disabled`, `oidc_unavailable`, `oidc_state`, `oidc_denied`, `oidc_signing_key` (the provider signed the ID token with the client secret, HS256, instead of a key: refused; a signing key has to be selected at the provider), `oidc_failed`, `internal`.
- `POST /auth/logout` → deletes the session and ends the notifications on the device it was used on. 204.
- `POST /auth/logout-all` → deletes every session of the caller, the current one included, and all their devices for notifications ("sign out everywhere"). 204; 401
  without a valid session. Other browsers notice at their next request, or when their event stream ends (within a heartbeat).
- `POST /auth/dev-login` `{email, name}` → only when `BEE_DEV_AUTH=true`. 204 plus cookie.
  With an empty or missing `name` a known user keeps theirs, and a new one gets the part of the address before the `@`.
- `GET /auth/config` → `{dev_auth: bool, oidc: bool, demo_users?: [{name, email}], source_url?: string}` (public; lets the login page decide what to show).
  `demo_users` are the people of `beeproject seed`, only where the dev login answers and only if they exist.
  `source_url` is `BEE_SOURCE_URL`, for the link to the source code; absent when not set.
- Session: opaque random token in cookie `bee_session` (HttpOnly, SameSite=Lax); only its SHA-256 is stored. It ends
  30 days after the sign-in, whatever its use: the next request gets 401 and the browser goes through the identity
  provider again. Nothing extends a session.
- CSRF: mutating requests must have a same-origin `Origin` (or `Sec-Fetch-Site: same-origin`); otherwise 403. Behind https
  the origin must be https. A JSON body must be sent as `Content-Type: application/json`, otherwise 415.
- The dev login only answers requests sent to `localhost` (or a loopback address) or to the host of `BEE_BASE_URL`; its
  sessions end when the server starts without `BEE_DEV_AUTH`.
- Every `/api/v1/*` request without a valid session returns 401.

## Conventions

- JSON, snake_case. Timestamps RFC 3339 UTC. Dates (`planned_start_date`, `due_date`) `YYYY-MM-DD`; a planned start after the due date is a `validation` error. IDs are integers.
- Errors: `{"error": {"code": "not_found", "message": "…"}}` with a fitting HTTP status.
  Codes: `bad_request`, `unauthorized`, `forbidden`, `not_found`, `conflict`, `validation` (with `fields: {name: message}`), `one_assignee` and `status_from_subtasks` (with `fields`, see *Tasks*), `dependency_cycle`, `too_large`, `internal`.
  Statuses: `validation`, `one_assignee` and `status_from_subtasks` are 422, `conflict` and `dependency_cycle` 409, `too_large` 413; a wrong method on a known path is 405 with code `bad_request`.
- `PATCH` is partial: only keys that are present change. `null` clears nullable fields.
- There are no quotas, and some lists and texts are bounded only by the size of a request; wiki uploads are held in memory. An instance is for people who trust each other: [deployment.md](deployment.md), *Known limits*.
- Roles per project: `owner` (everything incl. settings, members, delete), `member` (all task work), `viewer` (read only). Non-members get 404 for the project and everything in it.
- Any signed-in user may create a project and becomes its owner. All users of the instance are visible to each other (small-team tool).
- Priority values: `urgent`, `high`, `medium`, `low` (default `medium`). Stored as 3, 2, 1, 0.
- Status categories: `backlog`, `ready`, `active`, `done`.
- Default statuses of a new project: Idea (backlog), To be refined (backlog), Ready (ready), In Progress (active), Done (done). Created with `locale: "de"` they are named Idee, Zu klären, Bereit, In Arbeit, Erledigt. Afterwards the names are plain data: they are not translated when read, and can be renamed like any status.
- Task reference `ref` = `<project key>-<number>`, e.g. `BEE-42`. Project keys: 2–6 chars, `A-Z0-9`, starting with a letter, unique.

## Objects

```jsonc
// User
{"id": 1, "name": "…", "email": "…", "avatar_url": null}
// avatar_url is the picture the user uploaded in BeeProject (`PUT /me/avatar`, a path of this API), otherwise the
// OIDC `picture` claim, refreshed on every login (an absolute URL), otherwise null: the UI then shows initials on a
// colour derived from the user id. A login never replaces an uploaded picture.

// Project
{"id": 1, "key": "BEE", "name": "…", "description": "markdown", "role": "owner",
 "archived": false, "currency": "EUR", "target_date": "2027-06-12" | null,   // the day it is all for: the wedding, the move
  "created_at": "…", "open_task_count": 12,   // top-level tasks that are not done and needed
  "members": [Member],                        // by name; in every Project, also in the list
  "watching": false,                          // the caller watches every task of it (see Watching)
  "multiple_assignees": true,                 // false: one person per task (see Tasks)
  "shared_task_count": 0,                     // open tasks and subtasks with several assignees
  "color": "sage" | null}                     // a key of the interface's palette, null: not chosen

// Member
{"user": User, "role": "member"}

// Status
{"id": 1, "project_id": 1, "name": "Ready", "category": "ready", "position": 2, "color": "#3b82f6"}

// Label
{"id": 1, "project_id": 1, "name": "bug", "color": "#ef4444"}

// TaskSummary – used in lists, board, todo, graph, references
{"id": 7, "ref": "BEE-42", "project_id": 1, "number": 42, "parent_id": null,
 "title": "…", "status_id": 3, "status_category": "ready", "priority": "high",
 "assignees": [User],              // who does it, in the order they were assigned; [] for nobody
 "label_ids": [1, 2],               // its own labels
 "inherited_label_ids": [3],       // the labels of the task a subtask belongs to; [] for a task that is no subtask (see Tasks)
 "planned_start_date": "2027-01-10" | null,   // planning: when one intends to start
 "due_date": "2027-01-31" | null,
 "repeat": "month" | null,         // "week", "2_weeks", "month", "3_months", "6_months", "year"; null: never (see Tasks)
 "repeat_next": {"id": 9, "ref": "BEE-51", "planned_start_date": null, "due_date": "2027-02-28"} | null,   // the task that was
                                  // made when this one was done
 "started_at": "…" | null,          // read-only: when the task entered an `active` status (see Tasks)
 "position": 1024.0,
 "subtask_count": 5, "subtask_done_count": 3,        // without the subtasks that are not needed,
 "subtask_not_needed_count": 0,                      //   which are counted here (see "Depending on a decision" under Tasks)
 "checklist_count": 19, "checklist_done_count": 3,   // the tick boxes in the description (`- [ ]`, `- [x]`), all its lists
                                  // together, and the ticked ones; those in code, quoted text and comments do not count
 "blocked": true,                 // has at least one blocker that is not done (and needed), or waits for a decision
 "open_blocker_ids": [9],         // those blockers, by id; also tasks of projects the caller cannot see. [] without any
 "waiting_decisions": [DecisionRef],   // the open decisions it depends on, as a whole or on an option; [] without any
 "not_needed": DecisionRef + {"chosen": "Vinyl" | null} | null,   // another option was chosen than the one it depends on: which
                                  // decision, and what was chosen. null: needed, or done. Such a task is never `blocked`
 "blocked_by_count": 1, "blocks_count": 2,
 "comment_count": 4, "attachment_count": 1,
 "open_decision_count": 1,           // decisions on this task that are still open
 "commission_open_count": 1,         // commissions on this task that still need attention: not rejected, and not both done and fully paid
 "shopping_open_count": 2, "shopping_open_cents": 4598,   // shopping items in state `open` (still to buy; ordered ones do not count), and their sum
 "commissioned": {"title": "", "contractor": "Maler Müller" | null,           // who is on it or will come:
                  "appointment_start": "2027-01-12" | null, "appointment_end": null,  //   the commission in state `commissioned`
                  "appointment_start_time": "14:00" | null, "appointment_end_time": null} | null,  // with the earliest
                                     // appointment (those without one last), null without any
 "created_at": "…", "updated_at": "…", "completed_at": null}

// DecisionRef – a decision in the summary of another task
{"id": 3, "task_id": 7, "ref": "BAD-3",      // the task the decision is on
 "question": "Fliesen oder Vinyl?" | null}   // null (like `chosen`) when that task is in another project: a reader of the
                                             // summary may not be allowed to see it, and all get the same summary

// Task (detail) = TaskSummary plus
{"description": "markdown", "created_by": User,
 "parent": TaskSummary | null,
 "subtasks": [TaskSummary],       // ordered by position
 "blocked_by": [TaskSummary],     // may be in other projects; if the caller cannot see that project
 "blocks": [TaskSummary],         //   the entry is {"id":…, "ref":"XYZ-3", "restricted": true}
 "depends_on_options": [{"option_id": 4, "decision_id": 3, "state": "open" | "chosen" | "not_chosen",
                         "option": "Fliesen", "question": "Fliesen oder Vinyl?", "chosen": "Vinyl" | null,   // these are null and
                         "task": TaskSummary}],   // the task the decision is on is in the restricted form if the caller cannot see it
 "depends_on_decisions": [{"decision_id": 3, "state": "open" | "decided", "question": "Fliesen oder Vinyl?", "chosen": "Vinyl" | null,
                         "options": [{"id": 4, "title": "Fliesen"}],   // waits for it as a whole; question, chosen and options are
                         "task": TaskSummary}],   // null, null and [] where the task (here also this very one) is in the restricted form
 "attachments": [Attachment],
 "watching": true, "watch_reason": "assigned", "watchers": [User]}   // see Watching

// Comment
{"id": 1, "task_id": 7, "author": User, "body": "markdown", "created_at": "…", "updated_at": "…", "edited": false}

// Activity
{"id": 1, "task_id": 7, "actor": User, "kind": "status_changed", "data": {"from": "Ready", "to": "Done"}, "created_at": "…"}
// Rows written by applying a proposal of the assistant carry "via": "assistant" in data (see Assistant).
// kinds: task_created, title_changed, description_changed, status_changed, priority_changed,
//        assignee_changed, planned_start_changed, due_date_changed, repeat_changed, label_added, label_removed, parent_changed,
//        dependency_added, dependency_removed, option_dependency_added, option_dependency_removed,
//        decision_dependency_added, decision_dependency_removed, subtask_added, attachment_added, attachment_removed,
//        comment_added, shopping_item_added, shopping_item_changed, shopping_item_removed,
//        decision_added, decision_decided, decision_reopened, decision_removed,
//        commission_added, commission_changed, commission_moved, commission_removed
// data carries human-readable from/to values (names, refs), so the UI can render without lookups.
// task_created: {"title"}, plus "repeats": ref where it follows a repeating task that was done; title_, status_, priority_,
//   planned_start_, due_date_, repeat_ and parent_changed: {"from", "to"} (status names, priority names, dates, the values of
//   `repeat`, parent refs; null for "none"); description_changed: {};
//   status_changed carries "automatic": true where the status followed the subtasks (see Tasks); the actor is who changed those;
//   assignee_changed: {"from": [name], "to": [name]}, everybody assigned before and after ([] for nobody);
//   label_added/_removed: {"label": name}; subtask_added (on the parent): {"subtask": ref, "title"};
//   dependency_added/_removed: {"blocked_by": ref} on the waiting task and {"blocks": ref} on the blocker (the ref only,
//   as the other task may be in a project the reader cannot see).
//   option_dependency_added/_removed, on the waiting task: {"decision_of": ref, "question", "option"}; question and option are
//   null when the decision is on a task of another project. Also logged when the option or its decision is deleted.
//   decision_dependency_added/_removed: the same without "option". Where one form replaces the other only the new one is logged.
// shopping_item_added/_removed: {"name"}; shopping_item_changed: {"name", "changes": [{"field": "state", "from": "open", "to": "ordered"}]}
//   with field name, state, quantity, unit_price_cents, url, vendor or note (note: from and to are null). Reordering is not logged.
// decision_added/_removed: {"question"}; decision_decided/_reopened: {"question", "from", "to"} with option titles (null for none).
//   Edits of the question, the options (also their prices) or only the rationale are not logged.
// commission_added/_removed: {"title", "contractor": name | null}; commission_changed: the same plus "changes" as above, with field
//   title, state, contractor (names), quote_cents, final_cents, appointment_start, appointment_end,
//   appointment_start_time, appointment_end_time, note (from and to null)
//   or payment_cents (a payment: from null when added, to null when removed, equal when only its date or note changed). Entries
//   from before 2026-12-22 may have the field paid (true or false).
// commission_moved: {"title", "contractor", "to": ref} on the task it left and {"title", "contractor", "from": ref} on its new one.

// Attachment
{"id": 1, "task_id": 7 | null, "filename": "a.png", "content_type": "image/png", "size": 1234,
 "url": "/api/v1/attachments/1/raw", "is_image": true, "uploader": User, "created_at": "…"}

// ShoppingItem – something to buy for a task
{"id": 1, "task_id": 7, "name": "M3 screws, 100 pcs", "url": "https://www.amazon.de/dp/…" | null,
 "vendor": "amazon.de" | null,        // derived from the url's host unless set explicitly
 "quantity": 2, "unit_price_cents": 799 | null, "total_cents": 1598 | null,
 "state": "open" | "ordered" | "bought", "note": "markdown" | null, "position": 1024.0,
 "created_by": User, "created_at": "…", "updated_at": "…", "bought_at": null}
// One currency per project (`Project.currency`, ISO 4217, default "EUR"); prices are integer cents.

// Decision – a question on a task with several options, decided later
{"id": 1, "task_id": 7, "question": "Which database?", "context": "markdown" | null,
 "state": "open" | "decided",
 "options": [{"id": 1, "title": "SQLite", "description": "markdown" | null,
              "price_cents": 240000 | null,   // what this option costs, in the project's currency; null: not known (not "free")
              "position": 1024.0,
              "tasks": [TaskSummary]}],       // that are only needed if this option is chosen (restricted form where not visible)
 "chosen_option_id": 1 | null, "rationale": "markdown" | null,
 "decided_by": User | null, "decided_at": null,
 "tasks": [TaskSummary],                  // that wait until it is decided, whatever is chosen (restricted form where not visible)
 "created_by": User, "created_at": "…", "updated_at": "…"}

// Contractor – anyone hired or booked: a tradesperson, a caterer, a venue, a band; shared by the whole instance,
// so it can be reused across projects. The UI calls them "Dienstleister" / "Service providers".
{"id": 1, "name": "Elektro Müller", "trade": "Elektriker" | null,   // free text with suggestions: the kind of service (electrician, caterer, venue …) "contact_person": null, "phone": null,
 "email": null, "website": null, "address": null, "note": "markdown" | null, "created_at": "…"}

// Commission – planning to hire or book a contractor for a task: a craftsman for a job, a caterer, a venue to rent.
// Several per task are normal: one per quote.
{"id": 1, "task_id": 7, "contractor": Contractor | null,      // null while nobody is found yet
 "title": "Rewire the kitchen" | "",      // "" is the normal case: it is about getting its task done; a title tells different jobs on one task apart
 "state": "planned"        // someone has to be found or asked
        | "requested"      // quote requested, waiting for it
        | "quoted"         // quote received, to be decided
        | "commissioned"   // order placed
        | "done"           // work finished
        | "rejected",      // declined, or another quote was taken
 "state_since": "…",                                         // when it was created or its state last changed
 "quote_overdue": false,          // `requested`, and no answer for 10 days: time to ask again
 "quote_cents": 185000 | null, "final_cents": null,          // quoted and invoiced amount; the price is the latter, else the former
 "payments": [{"id": 3, "amount_cents": 50000, "date": "2027-01-05", "note": "Deposit" | null, "created_at": "…"}],   // by date
 "paid_cents": 50000,             // the sum of the payments
 "open_cents": 135000 | null,     // still to be paid: 0 unless `commissioned` or `done`, null while the price is not known
 "paid": false,                   // `commissioned` or `done`, and the payments cover the price
 "appointment_start": "2027-02-01" | null, "appointment_end": null,   // when they come, or the booked period
 "appointment_start_time": "14:00" | null,   // HH:MM: when they come on the first day; null: no time is known
 "appointment_end_time": null,               // HH:MM: when it ends on the last day
 "note": "markdown" | null, "position": 1024.0,
 "created_by": User, "created_at": "…", "updated_at": "…"}

// Notification
{"id": 1, "kind": "assigned" | "commented" | "unblocked" | "mentioned" | "changed",
 "task": TaskSummary, "actor": User | null, "read": false, "created_at": "…",
 "activity": {"kind": "status_changed", "data": {"from": "Ready", "to": "Done"}} | null}   // see Watching
```

## Endpoints (all under `/api/v1`)

### Session and users
- `GET /me` → `User` plus `"admin": true | false`: whether the caller is an admin of the instance (`BEE_ADMINS`). Only this
  endpoint carries `admin`; the `User` that `PUT`/`DELETE /me/avatar`, `GET /users` and `user.updated` return does not,
  so a client keeps the flag when it replaces its user object with one of those.
- `GET /users` → `[User]`
- `PUT /me/avatar` multipart: `file` → `User`. The caller's profile picture: a JPEG, PNG, WebP or GIF of at most
  10 MB (or `BEE_MAX_UPLOAD_MB` if that is less; 413 above) and 32 megapixels (8 with 16 bits per channel), recognized by its content; anything else
  is 422 on `file`. The server never keeps the file: it cuts the largest centred square out of it, turns it upright as
  its EXIF orientation says, scales it to 384 × 384 and encodes it anew as JPEG (transparency becomes white), so no
  metadata of the original is ever served. A client that lets the user choose the detail sends the chosen square.
  `avatar_url` becomes `/api/v1/avatars/{key}` with a new random key for every upload.
- `DELETE /me/avatar` → `User`, with the picture of the sign-in or none. Fine without an uploaded picture.
- `GET /avatars/{key}` → the picture (`image/jpeg`) for every signed-in user, `Cache-Control: private, max-age=31536000,
  immutable`: an address never gets another picture. 404 once the picture was replaced or removed.
- Both changes send `user.updated` to everybody.

### Projects
- `GET /projects?archived=false` → `[Project]` (only where the caller is a member; `archived=true` lists only the archived ones)
  With `details=true` each one also has its `statuses` and `labels`, as in `GET /projects/{id}`: for views over all projects.
- `POST /projects` `{key, name, description?, currency?, target_date?, locale?}` → `Project` (201). `locale` (`"de"` | `"en"`, default `"en"`, anything else → 422) is the language of the default statuses' names; it is not stored.
- `POST /projects/{id}/duplicate` `{key, name, tasks?, decisions?, shopping?, members?, target_date?}` → `Project` (201): a new
  project made from this one, archived or not, by anybody who can see it; the caller owns it. The four switches default to `true`.
  Always copied: description, colour, currency, the rule for assignees, columns, labels. `tasks`: the tasks with subtasks,
  descriptions, priorities, labels, assignees (as far as they are in the new project), `repeat` and the dependencies among them,
  numbered from 1 in the old order. Of a repeating task only the current one is copied: a `done` task that another one of the
  project follows (`repeat_next`) is left out, with its subtasks, decisions, shopping items and the dependencies on any of these. `decisions`: with their options, and what depends on them. `shopping`: the shopping items.
  (Both hang on tasks: without `tasks` there are none.) `members`: the members in their roles.
  Everything is open again: all tasks in the first column, decisions undecided, nothing bought, checklists unticked. Not copied:
  comments, history, bookings with quotes and payments, watches, dependencies on other projects, dates, and files, except for the
  pictures that a copied text shows, which the new project gets as its own. References to the project's tasks in those texts
  (`BEE-12`) become those of the new one; one that is left out is still named as before.
  With `target_date` the planned start and due dates come along, moved by the days between the old target date and this one (422 on
  `target_date` if the project has none). A repeating task goes on from its moved date; if that is the last day of a month too short
  for the day that was meant (the 31st, on 28 February), the next one is on that day again. Nobody is notified; the members get `project.updated`. A key in use → 409.
- `GET /projects/{id}` → `Project` plus `statuses: [Status]`, `labels: [Label]`
- `PATCH /projects/{id}` `{name?, description?, archived?, currency?, target_date?, multiple_assignees?, color?}` → `Project` (owner).
  `multiple_assignees: false` limits the project to one person per task from now on; tasks that have several keep them
  (`shared_task_count` says how many open ones there are). `color` is a key of the palette (`rose`,
  `peach`, `vanilla`, `pistachio`, `sage`, `lagoon`, `sky`, `lavender`, `lilac`, `stone`; anything else → 422) or `null`
  for none: the interface then takes a colour that follows from the project's id, the same for everybody. What a key
  looks like in the light and the dark theme is the interface's business (`web/src/app.css`).
- `DELETE /projects/{id}` (owner) → 204
- `PUT /projects/{id}/members/{user_id}` `{role}` → `Member` (owner; adds or changes)
- `DELETE /projects/{id}/members/{user_id}` → 204 (owner; and everyone for their own user id, in any role: leaving the project. The last owner cannot be removed, leave or be demoted → 409). The person removed gets `project.updated` once more and then 404 for the project.

### Statuses (owner)
- `POST /projects/{id}/statuses` `{name, category, color?}` → `Status` (201, appended)
- `PATCH /statuses/{id}` `{name?, category?, color?}` → `Status`
- `PUT /projects/{id}/statuses/order` `{ids: [..]}` → `[Status]`; `ids` names every status of the project once, else `validation`
- `DELETE /statuses/{id}?move_to={status_id}` → 204. `move_to` is required while tasks use the status. At least one status per project must remain, and at least one of category `done` (409; also when a `PATCH` would change the last one).
  A missing or wrong `move_to` is a `validation` error on that field. Moved top-level tasks go to the end of the target column.
  Tasks whose status category changes this way, or by a `PATCH` of the status, follow the `started_at`/`completed_at` rules under *Tasks*.
  Tasks with subtasks are not moved to `move_to`: they get the status that follows from their subtasks. All four calls can
  change it, as the rule looks at the categories and the order of the columns; each task it moves gets a `task.updated`.

### Labels (member)
- `POST /projects/{id}/labels` `{name, color}` → `Label` (201); names are unique per project (409)
- `PATCH /labels/{id}` → `Label`
- `DELETE /labels/{id}` → 204

### Tasks
- `GET /projects/{id}/tasks?include_subtasks=false&include_done=true` → `[TaskSummary]` (board data; top-level tasks unless `include_subtasks=true`)
- `GET /tasks?include_subtasks=false&include_done=true` → `[TaskSummary]`, the same for **all of the caller's projects that are not
  archived**, in one list. `GET /todo`, `GET /graph` and `GET /timeline` below work the same way: the answer, the parameters
  and the rules are those of the project's endpoint. Without any project they are empty.
- `POST /projects/{id}/tasks` `{title, description?, status_id?, priority?, assignee_ids?, planned_start_date?, due_date?, repeat?, label_ids?, parent_id?, before_task_id?}` → `Task` (201).
  Default status: the first by position; for a subtask see below. New tasks go to the end of their column (a subtask to the end of its parent's list), or in front of `before_task_id`, which follows the rules of `move` below (including the renumbering); the board's quick-add uses it to create at the top. A subtask's parent must be a top-level task of the same project.
  Labels and status must be the project's (`validation` otherwise).
  **Labels of a subtask:** the labels of its task hold for it as well. They are in `inherited_label_ids`, worked out when read and
  never written into its own `label_ids`, so they follow when the task's labels change (with a `task.updated` for each
  subtask), when the subtask moves to another task and when it becomes a task of its own (`[]` then). A label can be in both
  lists; show it once. `label_ids` in a request are always the task's own.
  **Assignees:** `assignee_ids` is the whole list, in order; `[]` or `null` is nobody. Whoever is new on it must be a member
  of the project (`validation` on `assignee_ids`); people who left the project stay on their tasks until they are taken off.
  In a project with `multiple_assignees: false` nobody can be added to a list that then has more than one: 422 with code
  `one_assignee` (replacing the one person, and taking people off a task that has several from before, both work).
  `assignee_id: id | null` is accepted as short for a list of one or of nobody, not together with `assignee_ids`.
  **Status of a task with subtasks:** it follows from the subtasks and cannot be set. All of them in a `done` status: the
  project's first `done` status. At least one `active`, or some done and some not: the first `active` status. Otherwise the
  status of the least advanced subtask (the one furthest to the left on the board). In a project without an `active` status a
  task that is partly done takes the status of its least advanced open subtask. It is worked out again whenever a subtask is
  created, moved, deleted, attached or detached and when the project's statuses change; the task then goes to the end of its
  new column, `started_at`, `completed_at` and "unblocked" follow as if somebody had moved it, and the activity row says
  `"automatic": true`. A `PATCH` or `move` with another `status_id` is a 422 with code `status_from_subtasks` (the status it
  has is accepted, so `move` still orders within the column). A task that loses its last subtask keeps its status and can be
  moved again. A subtask created without `status_id` starts in the project's first status, whatever the status of its task.
  Only the first subtask of a task starts in the status the task has at that moment, because the task follows it from then
  on; if the task is done, in the first `active` status (without one, the project's first).
  At the start of the server, tasks from before this rule are brought in line, without notifications and with the dates of
  their subtasks.
- `GET /tasks/{id}` → `Task`. Also `GET /tasks/by-ref/{ref}` → `Task`.
- `PATCH /tasks/{id}` `{title?, description?, status_id?, priority?, assignee_ids?, planned_start_date?, due_date?, repeat?, label_ids?, parent_id?}` → `Task`.
  `parent_id` can turn a task into a subtask (only if it has no subtasks itself) or back (`null`).
  A task whose status changes goes to the end of the new column; one that becomes a subtask to the end of the parent's list.
  Fields sent with the value they already have change nothing (no activity, no event, `updated_at` stays). The same
  assignees in another order are saved, but not logged.
- `POST /tasks/{id}/move` `{status_id, before_task_id: id | null}` → `TaskSummary`. Places the task in the column before the given task, or at the end. For subtasks it orders within the parent's subtask list (`status_id` optional there).
  `before_task_id` must be another task of that column (or another subtask of the same parent), else `validation`. Reordering alone does not touch `updated_at`.
  When the gaps between positions run out the list is renumbered, with a `task.updated` for every task of it.
- `DELETE /tasks/{id}` → 204. Moves the task into the trash with its subtasks, dependencies, comments, attachments and everything else
  on it (see *Trash*); `task.deleted` is sent for each subtask too, and `trash.changed`
- `POST /tasks/{id}/dependencies` `{blocked_by_id}` → `Task`. 409 `dependency_cycle` if it would create a cycle (also self-reference). The caller needs member role in the task's project and at least viewer in the other,
  although the blocker then changes for everybody there (activity entry, `blocks_count`, its rank in the todo view): the one
  exception to "viewer: read only", known and kept ([deployment.md](deployment.md), *Known limits*);
  a blocker that does not exist or that the caller cannot see is a `validation` error on `blocked_by_id`. Adding a dependency that exists changes nothing.
- `DELETE /tasks/{id}/dependencies/{blocked_by_id}` → `Task` (member role in the task's project is enough; 404 if there is no such dependency)
- **Depending on a decision.** Either on the decision as a whole (the task waits until it is taken, whatever is chosen) or on one or
  more of its options (the task is only needed if one of them is chosen). Per task and decision it is one of the two: adding one form
  replaces the other. Nothing is stored but the dependency, the rest follows from the decision.
- **As a whole.** `POST /tasks/{id}/decision-dependencies` `{decision_id}` → `Task`; `DELETE /tasks/{id}/decision-dependencies/{decision_id}`
  → `Task`. Rights, `validation` (on `decision_id`), 404 and adding twice are as for the two calls above. The decision may be on the
  task itself ("first decide how"); `POST /tasks/{id}/decisions` with `task_waits` does both in one step.
  - Decision open: the task **waits** (`blocked`, `waiting_decisions`). Taken: free. It is never "not needed" by it.
  - A decision nobody has to take any more, because it is open on a task that is not needed, holds nothing up.
  - Waiting for a decision on itself holds up a task's subtasks too, except those the task waits for itself (*Todo view*, rule 2).
  - The assignees of a task that can be worked on now get `unblocked`. Deleting the decision or its task takes the dependency away.
- **On an option.** `POST /tasks/{id}/option-dependencies` `{option_id}` → `Task`: the task is only
  needed if that option is chosen. `DELETE /tasks/{id}/option-dependencies/{option_id}` → `Task`. Rights, `validation` (on
  `option_id`), 404 and adding twice are as for the two calls above; the decision may be on a task of any project the caller sees. 409
  `dependency_cycle` when the decision is on the task itself.
  - Decision open: the task **waits** (`blocked`, `waiting_decisions`). Its option chosen: free. Another one chosen: **not needed**
    (`not_needed`). Changing or reopening the decision changes it back.
  - Several options of the same decision mean "one of these"; options of several decisions must all be chosen, and one that
    lost is enough for "not needed".
  - What is not needed keeps its status and is never moved or deleted. It blocks nothing (`open_blocker_ids` leaves it out), and the
    todo view, planned costs and open counts leave it out (see each view). Its subtasks are not needed either, and neither are tasks that depend
    on an open decision on it: nobody has to take that one now. A task that is done is done, whatever was decided.
  - A subtask that is not needed does not count for the status of its task and for `subtask_count`: when all others are done,
    the task is done. If none counts, the status stays and can be set by hand. (If the task is not needed itself, all count.)
  - The assignees of a task that waited or was not needed, and can be worked on now, get `unblocked`.
  - Deleting the option, the decision or its task takes the dependency away: the tasks are ordinary ones again, also those that were not
    needed. A client asks first and says so (`options[].tasks`).
- **Repeating.** `repeat` is an interval or `null` (never). When such a task becomes `done`, whatever brought that about (also the
  last of its subtasks), the next one is made in the same step:
  - It has the same title, description (nothing ticked in the checklists), priority, labels, assignees (without people who left the
    project), watchers, shopping items (all `open`) and subtasks (without those that are not needed), these with their
    dependencies among each other. Comments, attachments, decisions, bookings and dependencies on other tasks stay with the done one.
    It starts on top of the project's first column that is not a `done` one, and so do its subtasks.
  - `due_date` moves on by the interval, counted from the due date, not from the day the task was done: the 1st stays the 1st.
    Dates up to the day it was done are skipped. Without a due date it is counted from `planned_start_date`, without that from the last date of
    a subtask, and without any from the day it was done (in the time zone of who did it); the next one then has a `due_date`. All other dates
    keep their distance. A day a month does not have becomes its last one, and the month after has the day again (31 January, 28 February,
    31 March).
  - The repetition moves on: the done task has `repeat: null` and `repeat_next`. So `repeat: null` on the current task ends it, and so does
    deleting that task (restoring it from the trash brings the repetition back).
  - Opening the done task again takes the next one back (`task.deleted`) and gives the task its `repeat` back, unless anything was
    changed on the next one or its subtasks by then: it stays, keeps the repetition, and the task opened again is an ordinary one.
  - The next one sends `task.created` (also for its subtasks) and no notifications.
  - A subtask cannot repeat (`validation` on `repeat`); a task that becomes one stops. Neither can a task that has a `repeat_next`. A task
    that is not needed stays alone. Setting `repeat` on a task that is done makes the next one at once.
- `GET /search?q=…&project_id=?&limit=20` → `[TaskSummary]` over title, ref and description in all projects of the caller (command palette, dependency picker). Empty `q` returns the most recently updated tasks. Every word of `q` must match; for a subtask the title of its parent counts too, because the interface shows it as "Parent: Subtask" ("gästezimmer vorhänge" finds the subtask "Vorhänge montieren" of "Gästezimmer"). Tasks whose own title contains `q` come before those found only through the description or the parent.
  Every word of `q` must occur (case-insensitive); an exact ref comes first, then refs starting with `q`, then title matches, then the rest, each newest first.
  Subtasks and done tasks are included. Without `project_id` archived projects are left out. `limit` is 1 to 100.
  Only the first 200 characters and 12 words of `q` count.

`completed_at` is set when a task enters a `done` status and cleared when it leaves.
`planned_start_date` is the plan and freely editable. `started_at` is what actually happened and is never set by the client: it is set when a task enters an `active` status (by `PATCH` or by dragging it
into such a column), kept while it stays `active` or goes on to `done`, and cleared when it goes back to a `backlog` or
`ready` status. A task that goes straight to `done` gets `started_at` = `completed_at`. A task that comes back from `done` to
`active` keeps its old `started_at`. A task created in an `active` or `done` status counts as started (and completed) then.

### Trash
A deleted task is nowhere but here: not in any other list, count, sum, search, feed, summary, notification or tool of the assistant, every
address of it answers 404, and nothing waits for it. It can be restored for 30 days, then it goes for good. Projects, wiki pages and
what is deleted from a task (a comment, a file, a booking) do not come here. The ids of tasks and of what is on them are never
given to something else, also after a deletion.
- `GET /projects/{id}/trash` → `[TrashedTask]` (member), the latest first:
  `{task_id, project_id, ref, title, parent_title, subtask_count, deleted_by: User | null, deleted_at, expires_at}`. A task deleted
  with its subtasks is one entry; `parent_title` is set for a subtask that was deleted alone.
- `POST /trash/{task_id}/restore` `{undo?}` → `Task` (member). The task is back with its id, number, subtasks, comments, history, files,
  shopping items, decisions, bookings, watchers, notifications and repetition. It goes to the end of its column; with `undo: true`, meant for
  right after deleting, to its old place, and mails and pushes that were waiting for it are still sent. What has changed meanwhile:
  - A subtask goes back under its parent if that exists and is not a subtask itself now; otherwise it becomes a task of its own.
  - A status that is gone is replaced by the first one of the same category, else by the project's first.
  - Dependencies come back if the other end exists and no cycle would close. If the other end is in the trash too, the dependency is
    there again once both are restored.
  - Labels and service providers that were deleted, and the watches and notifications of people who left the project, stay away.
  - Nothing is logged and nobody is notified. The task and its subtasks send `task.created`.
- `DELETE /trash/{task_id}` → 204 (owner): deletes it for good, with its files.

### Comments and activity
- `GET /tasks/{id}/comments` → `[Comment]` (oldest first)
- `POST /tasks/{id}/comments` `{body}` → `Comment` (201; member)
- `PATCH /comments/{id}` `{body}` → `Comment` (author only, still a member)
- `DELETE /comments/{id}` → 204 (author or project owner)
- `GET /tasks/{id}/activity` → `[Activity]` (oldest first)

### Attachments
- `POST /projects/{id}/attachments` multipart: `file`, optional `task_id` → `Attachment` (201).
  Without `task_id` the upload is an inline image for markdown that is not listed on any task (used while writing a new task or a comment).
  It must then be an image (`is_image`), otherwise 422 on `file`. It is deleted once it is a day old and no markdown references it.
  Markdown embeds images as `![filename](/api/v1/attachments/{id}/raw)`.
  `content_type` is detected from the content; the client's claim and the file extension do not count.
- `GET /attachments/{id}/raw` → the file. Requires project membership. Images inline, everything else `Content-Disposition: attachment`; `X-Content-Type-Options: nosniff`. SVG is always served as attachment.
- `DELETE /attachments/{id}` → 204 (member)

### Todo view
- `GET /projects/{id}/todo?assignee=me|{user_id}|unassigned` (filter optional) →

```jsonc
{"decisions": [{"decision": Decision, "task": TaskSummary, "parent": TaskSummary | null,   // open decisions that tasks in `blocked`
                "effective_priority": "urgent", "waiting_count": 2}],                      //   wait for, and how many (rule 10)
 "next":    [{"task": TaskSummary, "effective_priority": "urgent",
              "boosted_by": TaskSummary | null,   // the task whose priority was inherited, if higher than own
              "unblocks_count": 3,
              "parent": TaskSummary | null,
              "commission_action": {"action": "confirm_done",  // what the user has to do about a commission of the task,
                                    "commission": Commission} | null}],   //   as in `next_actions` (rule 9); null for nothing
 "waiting_for_provider": [{"task": TaskSummary, "effective_priority": "high", "unblocks_count": 1,
              "parent": TaskSummary | null,
              "commission": Commission,           // the one it waits for: `task.commissioned`, or, with nobody booked, the
              "requested_count": 0}],             //   quote requested first; and how many requested quotes it waits for
 "blocked": [{"task": TaskSummary, "effective_priority": "high",
              "waiting_for": [TaskSummary], "waiting_decisions": [DecisionRef],   // here `question` is null only if the
              "parent": TaskSummary | null}]}                                     //   caller cannot see the decision
```

`GET /todo?assignee=…` is one ranking over all of the caller's projects that are not archived, by the same rules.

Rules (implemented in `internal/todo`):
1. Candidates are all tasks and subtasks of the project that are not in a `done` status.
2. A task is **blocked** if any of its blockers is not done. A subtask is also blocked if its parent is blocked, except by
   a blocker that is a subtask of the same parent or that itself waits for this subtask (both would wait forever).
   Open decisions the task depends on (`waiting_decisions`) hold it and its subtasks up in the same way, with the same exceptions: not
   the subtasks when the decision is on one of them, nor the one that the decision's task waits for. A decision on the task
   itself holds up its subtasks, too, except those it waits for by a dependency.
   `TaskSummary.blocked` only knows the task's own blockers, so a subtask in `blocked` may carry `false` there. A client that
   shows the same elsewhere (the board) works it out from the parent's `open_blocker_ids` and `waiting_decisions`.
   Tasks that are not needed are not listed, block nothing and hand no priority on, as if they were done.
3. A top-level task is not listed itself while subtasks of it are listed; they stand in for it. If none of its open
   subtasks is listed (all still in the backlog), the task stays in the list, so started work does not vanish. A task
   whose subtasks are all done is done itself. As its status cannot be set, a client offers no "start" or "done" on a task
   with subtasks.
4. **Actionable** (`next`): not blocked and own status category is `ready` or `active`. The parent's status does not matter
   for a subtask: it only follows from the subtasks, and one that is still an idea must not hide the ready ones.
   Tasks in `backlog` are not listed at all unless they hold up real work: a backlog task that a `ready` or `active` task
   waits for, directly or through others, is listed in `next` so the blocker becomes visible (in `blocked` if it is
   blocked itself). Ideas that only block other ideas stay out.
5. **Effective priority** = max of own priority, the parent's effective priority (for subtasks) and the effective priority of every open task it blocks, transitively (cross-project blockees count too).
   Blocking a task blocks its open subtasks as well (rule 2), so their priorities count too. `boosted_by` is the
   nearest task that has this priority itself.
6. Order of `next`: effective priority desc; then category `active` before `ready` before `backlog`; then due date asc (the earliest of the task's own and those of all tasks it can inherit a priority from by rule 5, none last); then `unblocks_count` desc (transitive count of open tasks waiting for it; for a subtask also those waiting for its parent); then `created_at` asc.
7. `blocked` is ordered by effective priority desc, then created_at. `waiting_for` lists the direct open blockers, for a subtask also those of its parent (rule 2).
8. The `assignee` filter only picks from the ranked list. A task of several people is
   everybody's: it is in the list of each. A subtask without an assignee counts as its parent's.
9. **Waiting for a provider**: a task that would be in `next` is in `waiting_for_provider` instead if at least one of its
   commissions waits for its provider and none needs the user. Whose turn it is follows from the action the commission
   has in `next_actions` (*Contractors and commissions*); both views use the same function (`Commission.NextAction`):

   | action | turn |
   |---|---|
   | `wait_for_appointment` (booked; the appointment has no date yet, is ahead or still running, its last day included) | the provider's |
   | `wait_for_quote` | the provider's until `quote_overdue` (10 days from `state_since`), then the user's (ask again) |
   | `confirm_done`, `decide`, `find`, `pay` | the user's |

   - So a task with nothing but a requested quote waits too, for 10 days. Nobody is booked then: `commission.state` is
     `requested` and `task.commissioned` is null, and a client must not show it as work under way.
   - With several commissions the user's turn wins. `commission_action` names one of them: `confirm_done` before `decide`,
     `wait_for_quote` (overdue only), `find`, `pay`.
   - Only the task's own commissions count. A parent's do not move its subtasks, and a subtask's do not move the parent or
     the other subtasks; rule 3 decides who is listed. A blocked task stays in `blocked`, whoever is booked for it; the
     provider behind a blocker is in `waiting_for[].commissioned`.
   - Open shopping items, open decisions and money still to be paid do not move the task back: they are shown on it.
   - Order: booked ones by `appointment_start` (none last) and on the same day by `appointment_start_time` (none first),
    then those that only wait for quotes, by `state_since` (the oldest request first; its tentative appointment does not
    count); equal ones by the todo order.
  - Only this view splits them off. "The todo order of the tasks" below and `ShoppingGroup.next` treat such a task as `next`.

10. **Decisions that hold something up** (`decisions`): the open ones that at least one task of `blocked` waits for, the one that
   holds up the most important task first; `effective_priority` is that task's. Taking it is the next step, so a client shows them with
   what to do next. The task a decision is on is not a blocker: it is neither pulled out of the backlog nor given a priority. With the
   `assignee` filter: where a waiting task or the task with the decision passes it. Decisions the caller cannot see are left out.

"The todo order of the tasks" in other lists: `next`, `blocked`, then the rest of the backlog (ordered like `next`), then not needed,
then done (latest first). A parent replaced by its subtasks has a place of its own there, by the same rules.

### Dependency graph
- `GET /projects/{id}/graph?include_done=false` → `{"nodes": [TaskSummary], "edges": [{"from": blocker_id, "to": blocked_id}], "decisions": [GraphDecision]}`.
  Contains the project's tasks and subtasks that take part in at least one dependency, plus the tasks from other projects on the far end of an edge (`restricted` form if not visible).
  Without `include_done`, dependencies with a done task on either end are left out, and so are tasks that have no others.
  `GraphDecision` is a decision tasks depend on:
  `{"id", "question", "state", "task": TaskSummary, "parent": TaskSummary | null, "options": [{"id", "title", "chosen": false, "task_ids": [7]}], "task_ids": [9]}`
  (its own `task_ids`: those that wait for it whatever is chosen),
  with all its options, also those nobody depends on (`task_ids: []`); the tasks are among `nodes`, the one the decision is on
  only if it takes part itself. `question` and `title` are null when the caller cannot see that task. A decision
  stays, open or decided, as long as a task that is not done depends on it; done tasks are left out as above.
- `GET /graph?include_done=false` → the same for all of the caller's projects that are not archived.

### Timeline (Gantt)
- `GET /projects/{id}/timeline?include_done=true` → `{"tasks": [TaskSummary], "edges": [{"from": blocker_id, "to": blocked_id}]}`.
  `GET /timeline` is the same for all of the caller's projects that are not archived, project by project (by name).
  All tasks and subtasks of the project (top-level tasks in board order: status, then position; subtasks follow their
  parent, ordered by position) and the dependencies among them. `include_done=false` leaves out done tasks, except a
  done parent that still has open subtasks, and subtasks of a done task that are not needed.
  The UI draws a bar from the start to `due_date`; for a done task to `completed_at`. The start is `started_at` once the
  task is started, and `planned_start_date` before that (drawn as planned, not yet running). A started task also shows
  its planned start as a faint marker, so a late or early start is visible. A started task without a due date is
  open-ended up to today. A task with only a due date shows as a marker on that day, one with only a planned start as
  an open-ended planned bar. Tasks with no date at all are listed in an "unscheduled" group.
  Dragging sends `PATCH /tasks/{id}`: the bar's end changes `due_date`; the start edge, or moving the whole bar, changes
  `planned_start_date` (and the due date with it when moved) as long as the task is not started. The actual start is
  not editable.

### Shopping lists
- `GET /tasks/{id}/shopping-items` → `[ShoppingItem]` (by position)
- `POST /tasks/{id}/shopping-items` `{name, url?, vendor?, quantity?, unit_price_cents?, note?, state?}` → `ShoppingItem` (201); quantity defaults to 1
- `PATCH /shopping-items/{id}` (same fields) → `ShoppingItem`. Setting `state` to `bought` sets `bought_at`, leaving `bought` clears it.
  `vendor: null` (or a vendor equal to the URL's host) lets the vendor follow the URL again. `url` must be absolute `http` or `https`;
  `quantity` is 1 to 1,000,000, a price is not negative, and `quantity` × `unit_price_cents` is at most 100,000,000,000.
- `POST /shopping-items/{id}/move` `{before_id: id | null}` → `ShoppingItem` (before an item of the same task, or at the end)
- `DELETE /shopping-items/{id}` → 204
- `GET /projects/{id}/shopping?state=open,ordered` (default: everything) →

```jsonc
{"currency": "EUR",
 "totals": {"open_cents": 12990, "ordered_cents": 4500, "bought_cents": 23000,
            "open_unpriced_count": 2,           // open items without a price
            "next_cents": 5990},                // sum of the open items of the "next" group
 "groups": [{"task": TaskSummary, "parent": TaskSummary | null,
             "effective_priority": "high",
             "next": true,                      // the task is in the state `next` of the todo rules
             "items": [ShoppingItem],
             "open_cents": 5990}]}
```

  Groups are tasks that have shopping items (subtasks count as their own group), ordered like the todo view: first
  the tasks in `next` in their todo order, then blocked ones, then backlog, then done. So the top of the list is
  what has to be bought next. Items of done tasks that are still open stay visible.
  A parent task whose subtasks stand in for it in the todo view keeps a group for its own items, at the place the todo
  order gives it (see *Todo view*), and counts as `next` when its own state is `next`.
  `state` filters the listed items (groups left without items are dropped); `totals` and a group's `open_cents` always
  cover all items, except that open items of a task that is not needed are not in `totals`. Items without a price count as 0 in the sums.
- Member role to change, viewer to read. Every change emits `task.detail_changed` and `task.updated` (the counts).

### Decisions
- `GET /tasks/{id}/decisions` → `[Decision]` (open first, then by creation)
- `POST /tasks/{id}/decisions` `{question, context?, options: [{title, description?, price_cents?}], task_waits?}` → `Decision` (201). Options may be empty at first, at most 50 (409 when adding more later).
  With `task_waits: true` the task waits for the decision from the start (*Tasks*, "Depending on a decision").
- `PATCH /decisions/{id}` `{question?, context?}` → `Decision`
- `DELETE /decisions/{id}` → 204
- `POST /decisions/{id}/options` `{title, description?, price_cents?}` → `Decision`; `PATCH /decision-options/{id}` `{title?, description?, price_cents?}` → `Decision`
  (`price_cents`: an integer from 0 to 100,000,000,000, `null` clears it; otherwise 422 with `fields.price_cents`);
  `DELETE /decision-options/{id}` → `Decision` (409 if it is the chosen one); `PUT /decisions/{id}/options/order` `{ids}` → `Decision` (`ids` names every option exactly once)
- `POST /decisions/{id}/decide` `{option_id, rationale?}` → `Decision` (state `decided`, sets `decided_by`/`decided_at`).
  Also changes the choice of a decided one. Without `rationale` the existing one stays, `null` clears it. The same option
  with another rationale only corrects the text (`decided_by`/`decided_at` stay).
- `POST /decisions/{id}/reopen` → `Decision` (state `open`, keeps the rationale as text, clears the choice)
- `GET /projects/{id}/decisions?state=open|decided|all` (default `open`) → `[{"decision": Decision, "task": TaskSummary, "effective_priority": "high"}]`,
  open ones in the todo order of their tasks (the decision that holds up the most important work first), decided ones newest first.
  Those that tasks of the todo view wait for come before the others, in the order of `decisions` there, with that priority if it is higher.
  With `all` the open ones come first. Open decisions of done tasks are listed last.
- Member role to change, viewer to read. Every change emits `task.detail_changed` and `task.updated` (the count).
- An open decision by itself does not block the task it is on; it holds up those that depend on it (*Tasks*), which can be that task.
  For the former the todo view and the cards show "decision open" so it is made first.

### Contractors and commissions
- `GET /contractors?q=` → `[Contractor]` by name; `q` finds those in which every word occurs somewhere, in any case.
  `POST /contractors` `{name, trade?, contact_person?, phone?, email?, website?, address?, note?}` → `Contractor` (201);
  `PATCH /contractors/{id}` (same fields) → `Contractor`; `DELETE /contractors/{id}` → 204 (409 while commissions use it).
  Any signed-in user may read and change them. `website` must be absolute `http` or `https`. A change emits
  `task.detail_changed` for the tasks with a commission of the contractor, a new name `task.updated` too (`commissioned`).
- `GET /contractors/{id}/commissions` → `[{"commission": Commission, "task": TaskSummary}]`: where the contractor was
  commissioned before, newest (`created_at`) first, in every state and from archived projects too, but only from projects
  the caller is a member of (any role). Others are left out without a hint. An unknown contractor is a 404. Amounts are in
  the currency of the task's project.
- `GET /tasks/{id}/commissions?include_subtasks=false` → `[Commission]` (by position, which is the order of creation; those of
  the subtasks, told apart by `task_id`, follow after the task's own)
- `POST /tasks/{id}/commissions` `{title?, contractor_id?, state?, quote_cents?, final_cents?, paid?, appointment_start?, appointment_end?, appointment_start_time?, appointment_end_time?, note?}` → `Commission` (201); state defaults to `planned`.
  `title` may be missing, `null` or empty: the commission then stands for its task, and is shown with the task's title where the
  task is not in view. It is sent as `""`.
- `PATCH /commissions/{id}` (same fields) → `Commission`; `DELETE /commissions/{id}` → 204.
  `PATCH` also takes `task_id`: it moves the commission to the end of another task of the same project (anything else is a
  `validation` error), with its state, payments and dates. Both tasks get the activity `commission_moved` and both events.
  Files in its note stay attached to the task they were uploaded to.
  An `appointment_end` needs a start and is not before it.
  The times are optional, `HH:MM` on the 24-hour clock, as on the clock where the work is done, without a time zone. A time
  needs an `appointment_start`, an end time a start time, and on a single day the end is later than the start. A stored time
  that a change of the dates leaves no place for goes away without an error, unless the same request sets it: with the date
  removed both, with a period made one day an end time that would be before the start. A client that
  only knows dates need not care. Whether an appointment is over is decided by the day, not by the time.
  Amounts are 0 to 100,000,000,000 cents.
- `POST /commissions/{id}/payments` `{amount_cents, date?, note?}` → `Payment` (201; the entries of `Commission.payments`):
  a deposit, a part or all of it, in any state; `date` defaults to today, `note` has at most 300 characters (plain text).
  `PATCH /commission-payments/{id}` (same fields) → `Payment`; `DELETE /commission-payments/{id}` → 204.
- `paid` in `POST` and `PATCH` is the short way. It is possible in the states `commissioned` (paid in advance) and `done`.
  - `true` adds a payment of the rest, dated today, and nothing when it is paid already. The answer of `PATCH` then has
    `"added_payment_id": 4`, so an undo can delete exactly that one.
  - `false` on a paid commission removes the payments that were entered last, one after the other, until something is open
    again: a deposit from before stays. On one that is not paid (yet) it does nothing.
  - It is evaluated after the other fields of the same request, so `{"final_cents": 200000, "paid": true}` pays the new rest.
- "Paid" needs a payment, also for a price of 0. A price that rises above what was paid opens the rest. While the price is not
  known, a deposit does not make it paid; `"paid": true` then adds a payment of 0, which says "settled", and which gets the
  rest as its amount when the price is entered.
- Payments stay whatever state the commission changes to (a deposit is lost when the venue is called off); who gets the money
  back deletes the payment.
- `GET /projects/{id}/commissions?state=requested,quoted` (default: everything) →

```jsonc
{"currency": "EUR",
 "totals": {"quoted_cents": 420000,        // per job the cheapest open quote, as an estimate of what is still to be ordered
            "commissioned_cents": 185000,  // ordered, not finished: what is still open of it
            "done_unpaid_cents": 0,        // finished: what is still open of it
            "paid_cents": 90000},          // all payments
 "next_actions": [{"action": "find" | "wait_for_quote" | "decide" | "wait_for_appointment" | "confirm_done" | "pay" | "turn_down" | "drop",
                   "commission": Commission, "task": TaskSummary, "effective_priority": "high"}],
 "appointments": [{"commission": Commission, "task": TaskSummary}],   // upcoming, by date and time
 "groups": [{"task": TaskSummary, "parent": TaskSummary | null, "commissions": [Commission]}]}
```

  `next_actions` is what the user has to do next about contractors, in the todo order of the tasks:
  `planned` → find, `requested` → wait_for_quote, `quoted` → decide, `commissioned` with a missing, future or still
  running appointment → wait_for_appointment, `commissioned` with one that is over → confirm_done (is it done?), `done`
  and not paid (something is still open) → pay. Whose turn each of them is: *Todo view*, rule 9. So every commission that `commission_open_count` counts has exactly one action.
  Nobody is hired for finished work: on a task that is done or not needed, `requested` and `quoted` → turn_down (tell them), `planned` → drop
  (it was not needed; remove it). The web interface offers to turn the quotes down when somebody ticks the task off.
  `appointments` are those of commissions that are neither `done` nor `rejected` (tentative ones before the order too,
  see the commission's `state`) and that are not over yet, by start: day, then time, those without a time first. "Today" is the server's local date.
  `groups` follow the todo order as well. `state` filters only `groups`; everything else always covers all commissions.

  The `totals`, in which no cent counts twice:
  - `paid_cents`: every payment, whatever the state of its commission.
  - `commissioned_cents`, `done_unpaid_cents`: `open_cents` of the commissions in state `commissioned` and `done` (0 while
    the price is not known).
  - `quoted_cents`: commissions of a task with the same title (trimmed, in any case), or without one, are offers for the same job. Per job
    the lowest `quote_cents` among those in state `requested` or `quoted`, less what was already paid for that one; nothing
    for a job with a `commissioned` or `done` one, as its offer is taken, and nothing for a task that is not needed. So an electrician and a painter on one task both count.
  - `planned` and `rejected` add nothing but their payments.

  Example: a barn booked for 1900 with a deposit of 500, photos done for 1350 with 300 paid, a florist called off with 50 paid,
  a buffet offered for 4160 and for 3890: paid 850, commissioned 1400, done unpaid 1050, quoted 3890.
- `GET /projects/{id}/costs` → the project's money at a glance, from shopping lists and commissions:
  `{"currency", "materials": {"open_cents", "ordered_cents", "bought_cents"}, "contractors": {"quoted_cents", "commissioned_cents", "done_unpaid_cents", "paid_cents"}, "spent_cents", "committed_cents", "planned_cents"}`
  (spent = bought + paid; committed = ordered + commissioned + done unpaid; planned = open + quoted; without the open items and quotes of tasks that are not needed).
- Member role to change, viewer to read. Every change emits `task.detail_changed` and `task.updated` (the count).

### Wiki
One wiki for the whole instance. Every signed-in user may read and write. Pages are markdown files in a git
repository inside `BEE_DATA_DIR/wiki` that the binary manages itself (go-git, no `git` executable needed); every save
is a commit authored by the user. SQLite only holds an index (tree, history, full text) that is rebuilt from the
repository when the two do not match.

```jsonc
// WikiNode – an entry of the page tree
{"path": "haus/heizung", "title": "Heizung", "children": [WikiNode], "updated_at": "…"}

// WikiPage
{"path": "haus/heizung", "title": "Heizung", "body": "markdown",   // without the title
 "revision": "<commit id of the last change to this page>",
 "updated_at": "…", "updated_by": User | null,   // the last edit; a move of the parent or a corrected link does not count
 "breadcrumbs": [{"path": "haus", "title": "Haus"}],
 "backlinks": [{"path": "…", "title": "…"}]}      // pages that link here

// WikiRevision
{"revision": "<commit id>", "message": "…",      // one line
 "automatic": true,                              // the message was generated (in English); false: the user wrote it
 "author": User | null, "author_name": "…", "created_at": "…"}   // author: null if nobody has the commit's e-mail address any more

// In the history of a page, plus where the page was after that commit and what happened to it
{…WikiRevision, "path": "haus/heizung", "title": "Heizung", "change": "added" | "changed" | "moved" | "deleted"}
```

**Paths.** A page's path is its slug path (lower case, `a-z0-9-`, at most 60 characters per level, derived from the
title with ä → ae and so on, made unique among siblings with `-2`, `-3` …). `history`, `diff`, `move` and `restore` are
never slugs. A changed title changes the slug, unless both titles give the same one. Wherever a request names a page, a
path the page had earlier works as well, as long as no other page has taken it; the response carries the current one.

**Repository.** A bare repository on the branch `main`; `git clone` gives a browsable tree. The page `haus/heizung` is the
file `haus/heizung.md`: the title as a `# ` heading, a blank line, the text. Its children live in the folder
`haus/heizung/`. `haus/.order` lists the children of `haus` in their order, one slug per line (`.order` for the top
level). Media are in `_media/`. Links between pages and to media are relative in the files, so they work in git web
interfaces; the API translates them: bodies always have `/wiki/<path>` and `/api/v1/wiki/media/<name>`.
Commit messages end with `Moved: <old> -> <new>` or `Restored: <old> -> <new> from <commit>` where the history has to follow
a page.

**Texts.** Line ends become LF, blank lines at the beginning and white space at the end are dropped. Links written with
`BEE_BASE_URL` in front, links to a page's earlier path and `[[Title]]` are replaced (below). So the body in the response
can differ from the one sent; the client goes on with the one from the response.

- `GET /wiki/tree` → `[WikiNode]`
- `GET /wiki/pages/{path...}` → `WikiPage`; `?revision=` returns the page as of that commit, with the path and links of that time.
- `POST /wiki/pages` `{parent_path: "" | path, title, body?}` → `WikiPage` (201), as the last child
- `PUT /wiki/pages/{path...}` `{title?, body?, base_revision, message?}` → `WikiPage` plus `"merged": bool`. `base_revision` is
  the `revision` of the page the user started from. If the page changed since, the server tries a three-way merge (by
  lines; `merged` is true when the result contains changes of others). If that fails, nothing is written: 409 with
  `{"error": {"code": "conflict", …}, "current": WikiPage | null}`, so the client can show both versions; to save anyway it sends
  the text again with `current.revision` as the base. `current` is null when the page was deleted in the meantime.
  `path` may be the one the page had at `base_revision`. Nothing changed: no commit, the same revision.
- `POST /wiki/pages/{path...}/move` `{parent_path, before_path: path | null}` → `WikiPage`. Moves the page with its
  children and reorders (`before_path`: a child of the new parent; null: last). Renaming (a new title changes the slug) and
  moving rewrite the links in other pages in the same commit, so links never break.
- `DELETE /wiki/pages/{path...}` → 204 (with its children; it stays in the history and can be restored)
- `GET /wiki/pages/{path...}/history?limit=50&before=<revision>` → `[WikiRevision with path, title, change]`, newest first
  (follows renames; works for deleted pages, too)
- `GET /wiki/pages/{path...}/diff?from=&to=` → `{"from": WikiRevision | null, "to": WikiRevision, "old_title", "new_title", "old": "markdown", "new": "markdown"}`
  (the client renders the diff). Without `to`: the latest revision; without `from`: the page's revision before `to`, null if there is none.
- `POST /wiki/pages/{path...}/restore` `{revision}` → `WikiPage` (a new commit with the old title and content). Also
  brings back a deleted page together with its children that were deleted; `revision` may then be the commit that deleted it.
- `GET /wiki/history?limit=50&before=<revision>` → recent changes of the whole wiki:
  `[{"revision": WikiRevision, "pages": [{"path", "title", "old_path": path | null, "change": "added" | "changed" | "moved" | "deleted"}]}]`.
  Only the pages somebody changed on purpose; children that moved or were deleted along and corrected links are left out.
- `POST /wiki/media` multipart `file` → 201 `{"url": "/api/v1/wiki/media/<name>", "filename", "content_type", "size", "is_image"}`;
  `GET /wiki/media/{name}` serves it with the same rules as attachments. Any type of file, `BEE_MAX_UPLOAD_MB` applies. Media
  are committed to the repository; the name comes from the file's name and a hash of its content, the content of a URL never changes.
- `GET /wiki/search?q=&limit=20` → `[{"path", "title", "snippet"}]` (full text; also part of the command palette). All words
  must occur; they match by their beginning and then inside of words, without regard to case and accents ("kueche" finds
  "Küche", "heizung" finds "Fußbodenheizung"). `snippet` is plain text, not HTML; matches are between U+0002 and U+0003.
- Links: ordinary markdown links to `/wiki/<path>`; `[[Title]]` (or `[[Title|text]]`) is accepted as a shorthand: saving turns
  it into an ordinary link to the page with that title (case does not matter, the first in the tree wins). Without such a page
  it stays as it is and becomes a link once the page is created. Task refs (`BAD-12`) link to tasks as everywhere. Markdown in
  tasks and comments may link to wiki pages the same way; those links are not rewritten, but earlier paths keep working.
- **Mirror:** with `BEE_WIKI_REMOTE_URL` set (plus `BEE_WIKI_REMOTE_TOKEN` for https or `BEE_WIKI_REMOTE_SSH_KEY` for
  ssh), every commit is pushed to that remote shortly after (debounced, retried). `GET /wiki/mirror` →
  `{"enabled": bool, "remote": "host/path" | null, "last_push_at", "last_error", "pending": bool}`. The mirror is push-only: the
  remote is a backup and a read-only clone source, changes made there are not pulled. It never forces: a remote with commits
  the wiki does not know is reported in `last_error` and left alone. Restoring from it: `git clone --bare <remote> <data dir>/wiki`.
- Print and PDF: the client offers a print view of a page or a subtree (`GET /wiki/export?path=&subtree=true` →
  `[WikiPage]` in tree order; without `path`, `subtree=true` gives the whole wiki); "save as PDF" is the browser's print dialog.
- Events to every signed-in user: `wiki.updated` `{path, old_path, revision, deleted, actor_id}` for each page whose text,
  title or path changed (`old_path` is null unless the path did), then `wiki.tree_changed` `{actor_id}` if titles, paths or
  the order changed. Neither has a `project_id`.

### Notifications
- `GET /notifications?unread=false&limit=50` → `{"items": [Notification], "unread_count": 3}` (newest first, `limit` up to 200; `unread_count` counts all unread ones. Projects the user has left are not included.)
- `POST /notifications/{id}/read` → 204; `POST /notifications/read-all` → 204. What this changes goes to all open sessions of the user as `notification.read`.
- Created for: assignment to someone else (`assigned`, for everybody new on the task); a comment on a task the user is assigned to, created or has commented on (`commented`); `@name` mention in a comment or description (`mentioned`); a task assigned to the user was blocked and is now free (`unblocked`): its last open blocker got done or was deleted (also as a subtask of a deleted task), the dependency on it was removed, or the decision it waited for was taken in its favour. Never for the actor's own actions.
  One comment notifies a person once: `mentioned` wins over `commented`. An edit notifies only those it newly mentions.
- A mention is `@` plus a project member's full name (`@Olga Meier`) or its first word if that is unambiguous in the project (`@Olga`); case does not matter, markdown code does not count.

### Watching, e-mail and the summary
**Watching.** A user watches a task or a whole project. A watcher gets a notification of kind `changed` for what happens on
the task, unless the watcher did it, or already gets a more specific notification for the same event (`assigned`,
`commented`, `mentioned`), or started to watch through this very change.
- **What is told:** every activity row except `label_added`, `label_removed` and `attachment_removed`: creation, title,
  description, status, priority, assignees, dates, parent, subtasks, dependencies, comments, attachments added, shopping items,
  decisions, bookings. Reordering writes no activity and tells nothing. One change that logs something on more than 10 tasks
  (deleting a column moves all its tasks) is a reorganisation and tells nothing at all. A new subtask is one piece of news:
  who watches the project hears `task_created` on the subtask, who watches only the parent hears `subtask_added` on it.
  A task whose status follows its subtasks is told only to who hears nothing else of the same change, unless the task is
  done with it: that is always told. Likewise a dependency and a moved booking, which are logged on two tasks: who watches both hears of it on the first (the
  waiting task; the task the booking left).
- A user starts watching a task **automatically** when they create it, are assigned to it, comment on it or are mentioned in
  it (`watch_reason` says which; who watches already keeps the reason they have). Tasks from before 2026-12-23 are watched
  by their assignee, creator and commenters.
- `PUT /tasks/{id}/watch` → `{"watching": true, "reason": "manual"}`; `DELETE /tasks/{id}/watch` →
  `{"watching": false, "reason": null}`. Both are idempotent and send `task.detail_changed` when something changed.
  `DELETE` is remembered: creating or commenting does not bring the watch back, and neither does a watch on the project; a
  new assignment or mention does. Who ended their watch also gets no `commented` notifications for the task any more
  (`assigned`, `mentioned` and `unblocked` are addressed to the person and still come).
- When somebody is taken off a task, their watch ends if its reason is `assigned` (they still hear of the change as
  `changed`); a watch for any other reason stays.
- `Task` (detail) carries `"watching": bool, "watch_reason": "manual" | "created" | "assigned" | "commented" | "mentioned" | "project" | null`
  (the caller's; `project`: only through the project) and `"watchers": [User]` (everybody, by name). Watching a subtask's
  parent does not watch its subtasks, except through the project.
- `PUT /projects/{id}/watch` / `DELETE …` → `{"watching": bool}`: watch every task of a project, new ones too. `PUT` also
  forgets the tasks of the project the user had stopped watching; `DELETE` leaves watches on single tasks alone. `Project`
  carries `"watching": bool`. The caller's own sessions get `project.updated`.
- Viewer role suffices. Leaving a project ends the watches in it.
- `Notification` has the kind `changed` and, for all kinds, `"activity": {"kind": "status_changed", "data": {…}} | null`: the
  activity row it is about (kinds and data as in `Activity`). For `changed` it says what changed; for `assigned` it is the
  `assignee_changed` or `task_created` row, for `commented` and `mentioned` the `comment_added` row (or `description_changed` /
  `task_created` for a mention in a description); `null` for `unblocked`, for a mention added by editing a comment, for
  notifications from before 2026-12-23 and when the row is gone. A change of three fields in one request makes three
  notifications.

**Settings** (per user, stored on the server).
- `GET /me/settings`, `PATCH /me/settings` (any subset of the writable keys; `email_kinds` and `push_kinds` may name a subset of the kinds) →

```jsonc
{"locale": "de" | "en",                    // language of e-mails; the UI sets it when the user switches language
 "timezone": "Europe/Berlin",              // IANA name
 "initialized": false,                     // read-only: false while locale or timezone were never set and are the server's
                                           //   defaults (BEE_DEFAULT_LOCALE, BEE_DEFAULT_TIMEZONE): the UI then sends both from the browser
 "email": "…",                             // read-only, from the identity provider
 "email_enabled": true,                    // master switch for all e-mail, the summary included
 "email_kinds": {"assigned": true, "mentioned": true, "commented": true, "unblocked": true, "changed": true},
 "email_delay_minutes": 15,                // 0 (at once: within half a minute), 15, 60, 240: how long notifications are collected
 "digest": "off" | "daily" | "weekly",
 "digest_time": "07:00",                   // HH:MM, local time in `timezone`
 "digest_weekday": 1,                      // 1 = Monday … 7 = Sunday; weekly only
 "push_kinds": {"assigned": true, "mentioned": true, "commented": true, "unblocked": true, "changed": true},   // see Notifications on the phone
 "mail_available": true}                   // read-only: false when the server has no SMTP configured
```

  Defaults: e-mail on for all kinds with 15 minutes, no summary. Wrong values are a `validation` error per field. A summary
  that is switched on or moved (kind, time, weekday or time zone) starts with the next time that comes: choosing 07:00 at ten
  o'clock sends nothing that day.
- `POST /me/settings/test-mail` → 204 once the mail server has taken a test message for the caller (in the caller's `locale`).
  The one mail that is sent while the request waits (up to 20 s). `409 conflict` without a mail server or without an address,
  `429` (code `conflict`) within 10 s of the last one, `502` with the code `mail_failed` and a message for the user when the
  server cannot be reached or refuses (the details are in the server's log).
- `GET /me/settings/summary-preview?digest=daily|weekly` → `{"empty": false, "subject": "…", "text": "…", "html": "…"}`: the
  summary the caller would get now, in their language; `empty: true` (and empty strings) when there would be nothing to send.
  `html` is a complete document with inline styles and no scripts or external resources: show it in a sandboxed `iframe`
  (`srcdoc`), never inside the page itself.

**Bundled e-mail.** Notifications are collected per user: the oldest one not yet looked at starts a window of
`email_delay_minutes`; when it ends, **one** e-mail goes out with everything that accumulated in it and is still unread in
the app, grouped by project and task ("Parent: Subtask" titles, who did what, a link to each task, comments as a short
plain-text excerpt), across all projects.
- A notification read in the app before the window ends is left out; if nothing is left, no mail is sent. Kinds switched off
  in `email_kinds` never go into a mail but still show in the app. Tasks of projects the user has left meanwhile are left out.
- Repeated changes are folded: a field that changed several times within the window is one line from its first value to its
  last, and one that is back where it was is no line. At most 6 lines per task and 25 tasks per mail, the rest as a count.
- The subject says what it is: "„Gästezimmer: Streichen“ – Jonas hat kommentiert", "3 Neuigkeiten in „Umbau Dachgeschoss“",
  "5 Neuigkeiten in 2 Projekten". A mail about a single task joins that task's thread (`References`).
- The window is not stored: it follows from the notifications that wait. Changing `email_delay_minutes` applies to the
  window that is open.

**Summary** (optional, `digest`). At `digest_time` every day, or on `digest_weekday`, in the user's time zone (daylight
saving included): per project the user's "next" tasks in the order of the todo view (5, the rest as a count; "the user's"
as the todo view's `assignee=me`), what is overdue or due soon (through tomorrow for the daily, 7 days for the weekly
summary; the user's tasks and those of nobody), what waits (blocked, and "waiting for provider"), as counts with links
what next task has nobody assigned, what is to buy and which decisions are open, the days left to the project's target date,
and how much was new on which tasks since the last summary. A project with no next, due or waiting task of the user is left
out, and when nothing is left there is no summary. Exactly one per day or week also across restarts; one that was due
while the server was down is sent late, up to 12 hours.

**Mail.** Multipart text and HTML in the user's `locale`, sender `BEE_SMTP_FROM`, links built from `BEE_BASE_URL`
(`/t/{ref}`, `/p/{key}/todo` …; they carry nothing but these public names), a footer link to `/settings#notifications`, and
`List-Unsubscribe` with `List-Unsubscribe-Post` (RFC 8058).
- `POST /mail/unsubscribe?token=…` → 200 `{"unsubscribed": true}` (a page for a browser), `404` for a token that is not
  valid. The token is signed by the instance, names one user and one kind of mail and does one thing: for a bundle it sets
  all of `email_kinds` to false, for a summary `digest` to `off`. It is the one address under `/api/` that needs neither a
  session nor a same-origin request: mail programs call it on their own. `GET` on the same address shows a page with a
  confirm button and changes nothing.
- Server settings: `BEE_SMTP_HOST`, `BEE_SMTP_PORT` (default 25; 465 with `tls`), `BEE_SMTP_FROM` (`bee@example.org` or
  `BeeProject <bee@example.org>`), optional `BEE_SMTP_USERNAME` and `BEE_SMTP_PASSWORD` (only ever sent over an encrypted
  connection), `BEE_SMTP_TLS` (unset: STARTTLS when the server offers it; `starttls`: required; `tls`: TLS from the first
  byte; `none`), `BEE_DEFAULT_LOCALE` (`en`) and `BEE_DEFAULT_TIMEZONE` (`UTC`) for users who have not set theirs. Certificates
  are checked against the system's trusted roots. Without `BEE_SMTP_HOST` nothing is sent, `mail_available` is false, and
  what would have been mailed is not made up for later.
- Sending never blocks a request. A message the server does not take is tried again after 1, 5 and 15 minutes, 1, 3, 6 and 12
  hours and then given up; one that is refused for good (5xx) at once; both are logged. Delivery is at least once: a crash
  between the mail server's answer and the note of it sends the same message (same `Message-ID`) again.

### Calendar
One secret link per person. A calendar program subscribes to it and shows what is due, read only.
- `GET /me/calendar` → `{"feed": CalendarFeed | null}` (`null`: no link):

```jsonc
{"all_tasks": false,              // also tasks that others have; otherwise one's own and those of nobody
 "appointments": true,            // appointments with service providers
 "target_dates": true,            // target dates of the projects
 "created_at": "…",               // of the link
 "last_used_at": "…" | null}      // when a calendar last fetched it, to about ten minutes
```

- `POST /me/calendar` → 201 `{"feed": CalendarFeed, "url": "https://bee.example.org/calendar/{token}.ics"}`: a new link. The one before
  stops working, the three choices stay. **Only this answer has the `url`**: the server keeps a SHA-256 of the token, so
  the link can be replaced but not shown again.
- `PATCH /me/calendar` (any of the three choices) → `{"feed": CalendarFeed}`, 404 without a link. The link stays the same.
- `DELETE /me/calendar` → 204: the link stops working.

**The feed.** `GET /calendar/{token}.ics` (not under `/api/v1`) → `text/calendar`, without a session; cookies are ignored. The token is 256 random bits.
- It shows what its owner may see at the moment of the request: their projects without the archived ones, in their language.
  - Open tasks with a due date, on that day, as "Parent: Subtask". Done ones and those that are not needed leave. A subtask
    without anybody belongs to who has its parent, as in the todo view.
  - With `appointments`, the commissions with a date, whoever has the task: "Provider: what for", over all days of the
    period. `commissioned` ones stay whatever becomes of the task; `done` ones stay unless they were done before their
    day; those before the order are marked "(not booked yet)" and `STATUS:TENTATIVE`, and leave with a task that is done or
    not needed; `rejected` ones are not shown.
  - With `target_dates`, the projects' target dates.
  - Each has the project's name and a link back in its description (and as `URL`), never the text of the task, notes or amounts.
- What has no time of day is an all-day event (`VALUE=DATE`, the end is the day after the last one). No time zone plays a part:
  the day is the same everywhere. Nothing blocks time (`TRANSP:TRANSPARENT`).
- An appointment with an `appointment_start_time` is a timed event until its `appointment_end_time`, or for one hour without one.
  The time is taken on the clock of the calendar's owner (`timezone` in the personal settings) and written in UTC
  (`DTSTART:20270112T130000Z`), so every calendar shows it at the time that BeeProject shows. Over several days with only a start
  time it stays an all-day event, with "(from 08:00)" in its title.
- `UID` is a keyed hash in the form of a UUID and stays the same for the same task, appointment or project, so calendars update and
  remove events. `DTSTAMP` is the last change. `REFRESH-INTERVAL` and `X-PUBLISHED-TTL` ask for an hour; a program may
  look less often.
- A link that never existed, one that was replaced and one that was ended give the same 404. More than about 30 requests a
  minute for one link: 429 with `Retry-After`, the same for a link that does not exist.
- `Cache-Control: private, no-store`, `Referrer-Policy: no-referrer`. The request log shows `/calendar/…` without the token.

### Notifications on the phone
Web Push (RFC 8030, 8291, 8292): the same notifications also go to the browsers and installed apps in which the person has
switched them on. Mail is not affected; both are chosen on their own.
- `GET /me/push` → `{"public_key": "…", "devices": [{"id": 1, "name": "iPhone", "created_at": "…", "seen_at": "…"}]}`: the key
  to subscribe with (base64url) and the caller's devices, the one opened last first. Neither this nor any other answer has a
  device's address or keys.
- `POST /me/push/devices` `{"endpoint", "keys": {"p256dh", "auth"}, "name"}` (a `PushSubscription` as its `toJSON()` gives it) → the
  device. An endpoint that is known already becomes the caller's; at most 20 per person, the one not opened for longest goes.
  `validation` for an endpoint that is not https at one of the known push services (`*.push.apple.com`,
  `fcm.googleapis.com`, `jmt17.google.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`), and for keys that are none.
  With `"replaces": "<old endpoint>"` one of the caller's devices gets a new address (`pushsubscriptionchange`); 404 if it is none of theirs.
- `POST /me/push/devices/seen` `{"endpoint"}` → the device; the app calls it whenever it is opened with a subscription. 404 when the
  caller has no notifications there: removed elsewhere, or it was another person's, whose notifications end with this call. The
  app then drops the subscription.
- `DELETE /me/push/devices/{id}` → 204.
- `POST /me/push/devices/{id}/test` → 204 once the push service has taken a test message. `429` (code `conflict`) within 10 s of the
  last one, `409 conflict` when the device does not exist any more (it is removed), `502` `push_failed` when the push service
  cannot be reached or refuses.
- **What is sent:** every notification of a kind in `push_kinds` (in `/me/settings`) that is still unread 3 seconds after it was
  created; none for what one does oneself, as there is no notification. News of the same moment about one task is one message: its
  title is the task's ("Parent: Subtask"), its text what the subject of a mail would say ("Jonas hat kommentiert", with "(und 2
  weitere Änderungen)"), never the text of a comment or description. News about more than 3 tasks at once is one message that
  says how many. It is worded in the person's `locale` and opens `/t/{ref}`, or `/m/all/notifications`.
- The payload is a declarative push message: `{"web_push": 8030, "notification": {"title", "body", "lang", "navigate", "tag",
  "silent"}}`. Safari shows it by itself from iOS 18.4 on, elsewhere the service worker does.
- **When it ends:** signing out ends it on that device and "sign out everywhere" on all; so does a push service that answers 404
  or 410, and 60 days in which the app was not opened there. A session that expires does not end it.
- A push service that does not answer is asked again after 1, 5 and 30 minutes and 2 hours (later if it says so); after a day
  the message is dropped. It keeps a message for a day for a phone that is off.

### Administration
- `GET /instance` → what the installation is, for admins (everybody else 403 `forbidden`). Read only: all of it is set in the
  server's environment. No account names, passwords or tokens, and nothing about who gets which mail.

```jsonc
{"version": "v1.2.0", "base_url": "https://bee.example.org",
 "sign_in": "id.example.org",               // host of the identity provider, "" without one
 "dev_auth": false,                         // BEE_DEV_AUTH: anybody can sign in as anybody
 "admins": ["olga@example.org"], "users": 3, "projects": 5,   // everybody's projects, archived ones included
 "max_upload_mb": 25, "default_locale": "de", "default_timezone": "Europe/Berlin",
 "wiki_mirror": false,                      // whether BEE_WIKI_REMOTE_URL is set
 "mail": {"available": true, "server": "mail.example.org:587", "from": "bee@example.org",   // "" without a mail server
          "waiting": 0,                     // decided on and not taken by the mail server yet
          "failed": 0,                      // given up since the last one that went out
          "last_sent_at": "…" | null,       // test messages are not counted
          "last_error": "…" | null}}        // why the newest of those waiting or given up did not go out
```

### Assistant (design in [assistant.md](assistant.md))

**Instance settings.** One configuration for the whole instance, set by admins, kept in
`BEE_DATA_DIR/assistant.json` (mode 0600; never in the database). The conversations follow below.

```jsonc
// AssistantStatus – what every signed-in user may know. No key, no address, no instructions.
{"ready": true,                       // an admin set up a provider that can be asked: show the assistant
 "provider": {"label": "Claude", "kind": "anthropic", "model": "claude-opus-5-6"} | null,   // the default provider; label is the kind when the admin gave no name
 "write_access": "off" | "ask" | "always",
 "wiki_access": true, "shared_notes": true,
 "web_access": false,                 // web research is switched on AND the provider in use can do it
 "attachments": ["image", "pdf", "text"],   // the kinds of files the provider in use takes with a message; [] : nothing can be attached, show no "+"
 "max_file_mb": 25, "max_files": 10,  // BEE_MAX_UPLOAD_MB; files with one message
 "usage": AssistantUsage}

// AssistantUsage – today, for the whole instance; the day ends at midnight in BEE_DEFAULT_TIMEZONE
{"day": "2026-12-23", "tokens": 48211, "cost": 0.31 | null,   // US dollars as far as known; null when nothing of today had a price
 "web_searches": 3, "limit": 500000,                          // 0: no limit
 "limit_reached": false}                                      // true: no turn starts until midnight

// AssistantConfig – admins only
{"providers": [AssistantProvider], "default": "p1",           // the id of the provider new conversations use
 "daily_limit": 500000, "write_access": "ask", "wiki_access": true, "shared_notes": true,
 "shared_instructions": "…",                                  // at most 2,000 characters
 "web": {"access": false, "allowed_domains": [], "blocked_domains": [], "max_searches": 5,
         "max_pages": 5, "page_tokens": 8000},              // pages read for one answer; tokens a page is cut at
 "ready": true, "usage": AssistantUsage,
 // for the form:
 "kinds": [{"kind": "anthropic", "base_url": "https://api.anthropic.com", "model": "claude-opus-5-6",   // the kind's address and default model
            "needs_key": true, "needs_base_url": false, "effort": true, "web": true,                   // web: this kind can research on the web
            "asks_pictures": false, "pictures": true}],   // asks_pictures: whether a model of this kind can look at pictures is the admin's to say; pictures: what is assumed until then
 "efforts": ["low", "medium", "high", "xhigh", "max"], "default_effort": "medium",
 "write_modes": ["off", "ask", "always"],
 "limits": {"providers": 8, "instructions": 2000, "domains": 50, "web_searches": 20, "default_web_searches": 5},
 "prices_date": "2026-12-23", "defaults_date": "2026-12-23"}  // when the price table and the default models were last checked

// AssistantProvider
{"id": "p1", "label": "Claude", "kind": "anthropic" | "openai" | "openrouter" | "openai-compatible",
 "base_url": "",        // "" is the kind's own address; required for openai-compatible
 "model": "",           // "" is the kind's default model
 "effort": "",          // "" is default_effort
 "has_key": true,       // the key itself is never sent
 "plain": false,        // the key travels over plain http (warn)
 "usable": true,        // has what its kind needs (a key; for openai-compatible an address and a model)
 "web": true,           // can research on the web
 "pictures": true,      // its model can look at pictures
 "attachments": ["image", "pdf", "text"]}   // as in AssistantStatus

// AssistantProbe – the answer of `test` and `models`
{"ok": true, "model": "claude-opus-5-6", "ms": 812, "usage": {"input": 20, "output": 2, "cache_read": 0, "cache_write": 0},   // test
 "models": [{"id": "claude-opus-5-6", "name": "Claude Opus 5.6", "context": 1000000, "price_in": 4, "price_out": 20}]}        // models; name and prices only from a provider at its kind's own address
{"ok": false, "code": "auth", "message": "the key was refused", "status": 401, "model": "…"}
```

- `GET /assistant/status` → `AssistantStatus`, for every signed-in user. The UI shows the assistant only while `ready`.
  `assistant.status` (SSE) carries the new status when an admin changed something a user can see.
- `GET /assistant/config` → `AssistantConfig` (admins; everybody else 403 `forbidden`, as for the three below).
- `PUT /assistant/config` → `AssistantConfig`. Body: `{providers: [{id?, label?, kind, base_url?, model?, effort?, key?, pictures?}],
  default?, daily_limit?, write_access?, wiki_access?, shared_notes?, shared_instructions?, web?: {access?,
  allowed_domains?, blocked_domains?, max_searches?, max_pages?, page_tokens?}}`. **`providers` is the whole list**: one that is not named is
  removed (at most 8); a provider without `id` is new and gets one (`p1`, `p2` …); `default` empty means the first.
  **Every other field keeps its value when absent.** `key`: absent keeps the stored key, `""` removes it, a text
  replaces it. A stored key stays with its address: changing `kind` or `base_url` of a provider that has a key
  without sending `key` is 422 on `providers.<i>.key` (otherwise an admin who never saw the key could point it at a
  server of their own). Refused values are 422 `validation` with `fields` named like the body: `providers` (too
  many, a bad or double id), `providers.<i>.kind|base_url|model|label|effort|key`, `default`, `daily_limit`,
  `write_access`, `shared_instructions`, `web.allowed_domains`, `web.blocked_domains` (also: both lists given),
  `web.max_searches` (1 to 20), `web.max_pages` (1 to 20), `web.page_tokens` (1,000 to 50,000; `limits` has the
  bounds). Domains are `example.org` or `example.org/path`, without scheme, port or wildcard.
  `pictures` counts for `openrouter` and `openai-compatible` only (absent: as it was, for a new provider true and
  false); without it nothing can be attached to a message.
- `POST /assistant/test` `{provider: {id?, kind, base_url?, model?, effort?, key?}}` → `AssistantProbe`: one tiny
  request to the provider as the form has it, saved or not (with the stored key of `id` under the rule above).
  `POST /assistant/models` (same body) → `AssistantProbe` with `models` (at most 500). **A provider's failure is an
  answer of status 200 with `ok: false`** and a `code` the UI has words for: `config` (the settings cannot work),
  `network` (no connection), `auth` (key refused), `rate` (busy, or the key's limit), `model` (unknown model or no
  such interface at the address), `request`, `provider` (failed or answered something else), `clock` (certificate
  not valid at the server's time), `timeout`, `empty`, `redirect` (the address redirects to another host),
  `no-tools` (the model cannot call tools), `refusal`. `message` is English and for the detail line only. 422 is
  for a form that cannot be sent at all (`kind`, `base_url`, `key`, here without the `providers.<i>.` prefix).
- **Addresses.** `https` anywhere; plain `http` only to the server itself or the local network (a private or
  loopback address, a name without a dot, `.lan`, `.local`, `.home.arpa`, `.internal`, `.fritz.box`), so a local
  model works and a key never crosses the internet unencrypted; never a link-local address; no user or query in the
  address. A redirect to another host is not followed (`redirect`).
- **What `test` and `models` give away.** The server asks an address an admin typed, from inside the household's
  network. So the answer holds only what the form needs: ok or a code, the HTTP status, and model ids of a plain
  shape (letters, digits, `. _ : / @ ~ + -`). What a server at an address of the admin's choosing wrote into its
  answer is never passed on (it goes to the server's log, with the key removed); only a provider at its kind's own
  address is quoted in `message`. The model's reply to the test is not returned either.
- **Kinds.** `anthropic` (Messages API through Anthropic's SDK), `openai` (OpenAI's chat completions),
  `openrouter`, `openai-compatible` (Ollama, LM Studio, vLLM and others; needs `base_url` and `model`). Effort is
  sent as `output_config.effort` (Anthropic), `reasoning_effort` (OpenAI), `reasoning.effort` (OpenRouter), and
  not at all to compatible servers.
- **Web research** (`web`) uses the provider's own tools, never a client of BeeProject's. It exists for kind
  `anthropic` (server-side `web_search` and `web_fetch`); for the other kinds `kinds[].web` and `providers[].web`
  are false and the UI says that web research is not available with that provider. `max_searches` bounds the
  searches of one answer and `max_pages` the pages read for it (the provider counts both over the whole answer);
  `page_tokens` is the length a page is cut at (`max_content_tokens` of the provider's tool). What is read of a page
  stays in the conversation and is sent again with every later request, so this is what a page costs. A conversation
  that began under other values gets the new ones with its next message. A search is billed by the provider on top
  of tokens (`usage.web_searches`).
- **Cost** is exact where the provider reports it (OpenRouter), computed from the list prices of `prices_date` for
  Anthropic's models (shown as "about"), and unknown otherwise (`null`).
- **The fake provider** (tests): with `BEE_DEV_AUTH=true` and `BEE_DEV_FAKE_LLM=true` the server mounts a scripted
  model at `/dev/fake-llm/`. A provider of kind `anthropic` with `base_url` `<BEE_BASE_URL>/dev/fake-llm/anthropic`
  (or any other kind with `…/dev/fake-llm/openai/v1`) then answers from a script: `PUT /dev/fake-llm/fake/script`
  `{key?, rules: [{when, times?, reply: {text?, calls?: [{name, input}], web?: [{search, results: [{url, title}]} |
  {fetch, title, text} | {…, error}], cite?, thinking?, stop?, status?, error?, delay_ms?, hang?, usage?}}], models?, meter?, window?}`;
  a rule answers when `when` occurs in the newest user message (for tool results: a line `result:<tool> <content>`).
  An attached picture is the line `[image image/jpeg 800x600]` there, a PDF `[pdf <name>]`, a text `[text <name>] <text>`;
  a file that is not what it says it is, or larger than the providers allow, is refused.
  `GET /dev/fake-llm/fake/requests` shows the requests the server sent. No test reaches a real provider.
  Like Anthropic, the fake binds a `thinking` block to the system prompt, the tools and the messages it was produced
  under and refuses a request that sends it back under others (400, in Anthropic's words), and it refuses a tool call
  without its result in the next turn. `POST /dev/assistant/new-build?mark=<text>` plays a deploy: conversations
  begun from then on get another system prompt and other tool descriptions, and no conversation is left in memory.
  With `meter: true` the fake reports usage as a provider does (a token for every four bytes of the request, read
  from the cache as far as an earlier request sent the same bytes); `window` is its model's context in such tokens,
  and a longer request is refused with "prompt is too long". It cuts a fetched page at the declared
  `max_content_tokens` and fails a web call beyond `max_uses` in one turn. `POST /dev/assistant/bounds?roll=&cold=
  &hard=&life=` sets the contexts (tokens) from which a conversation rolls over and the cache's lifetime
  (milliseconds) for a test; without a parameter the real value is back.

**Conversations.** Everything below belongs to the signed-in user: a conversation, its events and
proposals, the personal notes and instructions of another user are `404 not_found`, exactly like something that does
not exist, for admins too. The assistant reads and writes only through this API as the user who asks: it sees what
that user sees, a viewer's assistant cannot write, and a project the user leaves is gone at the next step.

```jsonc
// Conversation
{"id": "5f0c…", "title": "Was steht diese Woche an?",       // the start of the first message until renamed
 "provider": {"id": "p1", "label": "Claude", "kind": "anthropic", "model": "claude-opus-5-6"},
 "created": "…", "last": "…", "running": false,            // running: a turn is under way
 "seq": 42,                                                 // the number of its last event
 "web": false, "searches": 0,                               // it used the web (then every change asks, see below); searches the provider ran
 "usage": Usage}
// GET of one conversation adds "proposals": [Proposal] (as they are now) and "pending_notes": [{"id": "m1", "scope", "text"}]

// Usage – of one answer and the conversation
{"step": {"input": 1200, "output": 300, "cache_read": 9000, "cache_write": 0, "web_searches": 0, "web_fetches": 0},
 "total": {…same…}, "cost": 0.12, "approx": true,           // US dollars so far; absent when unknown; approx: from the price table
 "turn": {…same…}, "turn_cost": 0.03,                        // the answer under way or given last: every request since the
                                                             // person's message, with its searches and pages; cost as above
 "context": 10500, "budget": 300000,                         // tokens the last request carried, and the context from which the
                                                             // next message sets older details aside (state "rolled"); no end
 "today": 48211, "limit": 500000,                            // the instance's tokens today and the daily limit (absent: none)
 "searches": 2}

// Event – one step of a conversation. `seq` counts from 1 per conversation and never repeats.
{"seq": 7, "type": "…", "time": "…", …}
//  user      {"text": "…", "context": Context?, "attachments": [AssistantAttachment]?}
//            the person's message; context as sent, the draft's text left out; text is absent when only files were sent
//  state     {"state": "thinking" | "calling" | "done" | "stopped" | "idle" | "fresh" | "rolled" | "carried", "text"?, "code"?}
//            thinking: a request to the model starts. calling: it writes a tool call (text: the tool's name).
//            done: the answer is complete. stopped: the person stopped it. idle: the turn is over (always the last event
//            of a turn, after done, stopped or an error). fresh: the conversation goes on in a new session
//            that knows its texts only, because the provider's format changed, a setting took a tool away, or the
//            provider refused the stored conversation (text says which, English). Nothing for the person to do.
//            rolled: the same because the conversation's record at the provider had grown long; code says why:
//            "length" (the context reached `budget`), "cold" (it reached a third of that and the provider's cache
//            had run out, so sending it again would cost almost the full price), "model" (the provider refused it as
//            too long for the model). Show one quiet line: older details were set aside, it goes on.
//            carried: the first event of a conversation that continues another one; text is that one's title.
//  text      {"text": "…"}                                  a piece of the answer (markdown); join the pieces between two user events
//  tool      {"tool": {"id", "name", "label": {"de": "Liest Aufgaben", "en": "Reads tasks"}, "desc": "BAD", "done": false}}
//            one line per tool step: label in words, desc what this call asks for. It comes twice: when the call starts
//            and when it is answered ("done": true, "ms", and for a failure "failed": true with "error": why, up to 600
//            characters, English). Web steps of the provider look the same: name "web_search" (desc: the query) and
//            "web_fetch" (desc: host and path).
//  usage     {"usage": Usage}                               after each answer of the model
//  proposal  {"proposal": Proposal}                         a card, or its new state: replace the card with the same id
//  note      {"note": {"action": "remembered" | "forgot" | "pending" | "declined" | "undone", "note": {"id"?, "scope", "text"}, "pending"?: "m1", "of"?: 12}}
//            remembered / forgot: the assistant kept or forgot a note (offer Undo: `note-events/{seq}/undo`).
//            pending: it suggests a note and the person decides (`pending-notes/{pending}/confirm|decline`); the answer
//            comes as remembered or declined with the same "pending". undone: the note event with seq "of" was undone.
//  sources   {"sources": [{"url": "https://…", "title": "…"}]}   the web pages the answer before it rests on: show as links
//  error     {"code": "…", "text": "…"}                      the turn failed; text is English detail, have words for the codes:
//            the provider's (config, network, auth, rate, model, request, provider, clock, timeout, empty, redirect,
//            no-tools, refusal) and limit (daily limit), max_tokens (the answer was cut off),
//            files_long (what is attached is too long for the model),
//            interrupted (the server restarted while it answered: the person sends the message again or goes on).
//            full is no longer given out (a conversation has no end); events stored by older versions carry it,
//            and such a conversation goes on with its next message.
//            Next to the words belongs the one click that resolves it: send "please continue" (max_tokens, stopped,
//            full), send the last message again (rate, network, timeout, provider, empty, interrupted, request),
//            continue in a new conversation (request: `POST /assistant/conversations {from}`), open the settings
//            (an admin: auth, model, config, no-tools, limit, not_ready, off). Never "start a new conversation".
//            request: the provider refused the request (HTTP 400) although the server already tried the stored
//            conversation without the model's reasoning and from its texts; never a reason to start a new
//            conversation: say "send it again", and that an admin can test the connection.

// AssistantAttachment – a file attached to a message
{"id": "9f…", "name": "att1",             // name: what the assistant calls it, once its message is sent
 "kind": "image" | "pdf" | "text",        // how the model gets it
 "filename": "IMG_4711.jpg", "content_type": "image/jpeg", "size": 3145728,     // of the file as uploaded; the type is detected from the content
 "url": "/api/v1/assistant/attachments/9f…/raw",
 "view_url": "/api/v1/assistant/attachments/9f…/view", "width": 1677, "height": 2236,   // pictures only: as the model gets it, and its size
 "pages": 3}                              // PDFs only, where known

// Context – what the person looks at, sent with a message. All fields optional.
{"path": "/p/BAD/board",                 // the page's address
 "project": "BAD", "view": "board",      // the open project (key) and view
 "task": "BAD-12",                       // the open task (ref)
 "wiki_page": "haus/heizung",            // the open wiki page (path)
 "draft": {"kind": "task_description" | "comment" | "wiki_page", "text": "…"},   // unsaved text in an editor, at most 24 KiB
 "lang": "de"}                           // the page's language; the assistant answers in it
// The server reads the task and the page itself, as the user. While wiki access is off, wiki_page and a wiki_page
// draft are dropped.

// Proposal – a card: one batch of operations
{"id": "p1", "summary": "Teilaufgaben für die Dusche",      // the model's one line: the heading
 "state": "proposed" | "applied" | "discarded" | "undone",
 "auto": true,                                               // applied without asking (write access "always")
 "ask": "large" | "wiki" | "web",                            // why it waits although write access is "always"
 "items": [Item], "warnings": ["…"],
 "error": "…"}                                               // why the last apply or undo failed, or what an undo left (English)

// Item – one operation, as it will be written
{"op": "create_task" | "update_task" | "add_dependency" | "remove_dependency" | "add_option_dependency" | "remove_option_dependency" | "add_decision_dependency" | "remove_decision_dependency" | "add_shopping_item" | "add_decision"
     | "add_booking" | "add_comment" | "add_attachment" | "create_provider" | "update_provider" | "create_wiki_page" | "update_wiki_page",
 "project": "BAD",                                           // absent for the wiki and the address book
 "target": {"kind": "task", "ref": "BAD-2", "title": "Bad renovieren: Fliesen legen"}     // the existing thing: the task changed,
         | {"kind": "wiki_page", "path": "haus/heizung", "title": "Heizung"},              // the task a new item goes to, the parent of a new
                                                             // subtask or page. A task of the same batch has no ref yet, only its title.
         | {"kind": "provider", "title": "Elektro Brandt"},   // the service provider changed (Contractor); it has no address of its own
 "title": "Abdichten",                                       // names the new thing: task title, item name, question, page title
 "fields": [{"field": "status", "from": "Bereit", "to": "Erledigt"}],   // readable values; "from" only for changes. Fields: title,
                                                             // status, priority, assignee, planned_start_date, due_date, labels (lists of names),
                                                             // blocked_by ("BAD-2 Fliesen legen"), question and option (of a decision the task depends on), quantity, unit_price_cents, url, provider,
                                                             // state, quote_cents, appointment_start, appointment_end,
                                                             // appointment_start_time, appointment_end_time, option, option_price_cents;
                                                             // of an attached file: file (the name it was attached under, when it gets another);
                                                             // of a service provider: name (a rename), trade, contact_person, phone, email,
                                                             // website, address, each with where it comes from ("source", absent for name and
                                                             // possibly for trade): {"field": "phone", "to": "0123 …", "source": {"kind":
                                                             // "own_site" | "web" | "person" | "app", "url": "https://…", "title": "…"}}: a page of
                                                             // the business's own website, another page (both with url), said by the person,
                                                             // found in BeeProject
 "similar": "Maler Müller GmbH",                             // create_provider: an entry of the address book that may be the same business
 "texts": [{"field": "description", "old": "…", "new": "…"}],   // long texts, for a diff: description, note, context, comment, body, "option: <title>"
 "warnings": [],
 "state": "applied" | "undone" | "kept" | "failed",          // after apply or undo; kept: the undo left it, "note" says why
 "note": "it was changed since",
 "result": {"kind": "task", "ref": "BAD-31", "title": "…"}}  // what an applied operation made: link to it
```

- `GET /assistant/conversations` → `{"conversations": [Conversation], "ready": bool}`, the one used last first. A user keeps
  50; a new one drops the one used longest ago.
- `POST /assistant/conversations` `{lang?, from?}` → `Conversation` (201) with the default provider. `409 not_ready`
  without one. `from`: the id of a conversation of the caller that the new one continues: it is told that one's
  questions, answers and the web pages they rested on as texts with its first message, has its title and its attachments, counts as one
  that used the web when that one did, and begins with a `state: carried` event. Cards and usage do not come along.
  `404 not_found` for somebody else's, `409 busy` while that one answers.
- `GET /assistant/conversations/{id}` → `Conversation` with `proposals` and `pending_notes`;
  `PATCH …` `{title}` (1 to 120 characters) → `Conversation`; `DELETE …` → 204 (stops its turn; events, proposals and attachments go).
- `POST /assistant/attachments` multipart, one part `file` → `AssistantAttachment` (201): a file for a message that is
  still being written. `GET /assistant/attachments/{id}/raw` is the file as uploaded, `…/view` the picture as the model
  gets it (JPEG, upright, scaled down, without metadata); headers as for `GET /attachments/{id}/raw`.
  `DELETE /assistant/attachments/{id}` → 204 while its message is not sent, then `409 state`: it goes with the
  conversation. One that is never sent is deleted after a day. An attachment is its owner's alone: `404` for
  everybody else. Refused: `413 too_large` (`BEE_MAX_UPLOAD_MB`; a PDF 30 MB), `409 off` (the provider in use takes no
  files), and with 422 `file_type` (no JPEG, PNG, WebP, GIF, PDF or text), `file_heic`, `file_broken`, `file_locked` (a
  PDF with a password), `file_pages` (over 100 pages), `file_long` (a text over 200 KB), `file_pixels` (over 50
  megapixels), `file_empty`.
- `POST /assistant/conversations/{id}/messages` `{text, attachments?: [id], context?: Context}` → `202` with the `Conversation`. The turn runs
  in the server and goes on when the page is closed. `text` has 1 to 8,000 characters (`422 invalid`) and may be empty
  when there are `attachments` (ids of uploads; at most 10 and 30 MB together, `422 files_many`; `422 file_gone`, `422
  file_type` when the conversation's provider does not take one). A message that is sent again names the same ids, also
  in another conversation of the caller. `409 busy` while a
  turn runs, `409 not_ready`, `429 limit` (the daily limit). A conversation is never too long for a message: when
  its record at the provider has grown long, the turn goes on from the conversation's texts (`state: rolled`).
- `POST /assistant/conversations/{id}/cancel` → `Conversation`. Stops the turn, at the provider too.
- `GET /assistant/conversations/{id}/events?after=<seq>` → the events after `seq`.
  - With `Accept: text/event-stream`: a stream of `id: <seq>` / `data: <Event>` messages while the turn runs, ended by
    `event: end`. `Last-Event-ID` counts like `after`. Comments (`: keep-alive`) every 15 s. When no turn runs it sends
    what there is and ends at once: reconnect only after sending a message.
  - Otherwise a long poll: `{"events": [Event], "running": bool}`, at once when there are events or no turn runs, else
    after up to 25 s (then with no events).
  - The events are stored: the whole conversation can be read again with `after=0` at any time, also after a restart.
- `POST /assistant/conversations/{id}/proposals/{pid}/apply` → `Proposal` (state `applied`, items with `result`). The
  operations are sent through this API as the user, so activity, notifications, watching, live events and e-mails happen
  as if the user had done it; the activity rows carry `"via": "assistant"` in `data` (show "(vom Assistenten
  vorgeschlagen)"), a wiki change the commit message "Changed with the assistant". When an operation is refused, what was
  written before it is taken back: `422` with `{"error": {"code": "apply_failed", "message"}, "proposal": Proposal}`, the
  card still `proposed` with `error` and the failed item marked. `409 state` when it is not `proposed`, `409 off` when
  write access is off.
- `POST …/proposals/{pid}/discard` → `Proposal` (`discarded`).
- `POST …/proposals/{pid}/undo` → `Proposal` (`undone`). Takes the batch back as far as nobody changed those things
  since: a created task, item, decision, booking, comment or page is removed only if it is as the batch left it; a changed
  task gets back the fields that still have the batch's value. What stays has `state: "kept"` with a `note`, and `error`
  sums it up. Works also while write access is off.
- **Write access** (`AssistantStatus.write_access`). `off`: the model has no proposing tool. `ask`: every proposal is a
  card. `always`: a proposal that passes its checks is applied at once and arrives as one event, already `applied` with
  `auto: true` (offer Undo); it still waits as a card (`ask` says why) when it has more than 10 operations (`large`),
  touches a wiki page (`wiki`), or the conversation has used the web (`web`).
- **What a proposal can do**: create tasks and subtasks; change a task's title, description, status (also "done"),
  priority, assignee, dates and labels; add or remove a dependency on a task, on an option of a decision or on a decision as a whole; add a shopping item, a decision with options, a
  booking (states planned to commissioned, with a service provider that exists or that the same batch creates), a
  comment, a file the person attached to the conversation (`add_attachment`: it becomes an ordinary attachment of the
  task, as uploaded; an undo deletes that again); create or change a service provider; create or change a wiki page (wiki access on). Never: delete anything, project settings, statuses, labels, members, payments. At most 30
  operations a proposal, 100 proposals a conversation. A batch is checked before it becomes a card, with the validators of
  the endpoints it will use; the model gets the refusal and repairs it, so no invalid card is shown.
- **Service providers in a proposal.** Every contact detail needs a source, or the check refuses it; a source that is a
  web page must be one this conversation searched or opened. A name the address book has already is refused (in any
  case and spacing). Details from the web add a line to the provider's `note`, shown on the card like the rest of it:
  `Quelle (23.12.2026): https://… (Telefon, Adresse)` / `Source (2026-12-23): …`. Applying fails when somebody added the
  same name or changed the same fields meanwhile. Undo deletes a created provider unless it was changed or a booking
  uses it. The address book has no live event: a page that shows it loads it again after such a card was applied or undone.
- **Web research** happens inside the provider (see above). Each search and page read is a `tool` event, the pages an
  answer rests on a `sources` event. From the first web step on `Conversation.web` is true for good: write access `always`
  behaves like `ask`, and a note the assistant wants to keep is only suggested (`note` event `pending`).
- `POST …/note-events/{seq}/undo` → 204: takes back a `remembered` or `forgot` event (a `note` event `undone` follows);
  `409 state` when it was undone already.
  `POST …/pending-notes/{pending}/confirm` | `/decline` → 204 (a `note` event `remembered` or `declined` follows).

**Memory.** Personal notes are one user's; shared notes are the household's: every user reads, edits and deletes them.

```jsonc
// Note
{"id": 12, "scope": "personal" | "shared", "text": "…", "by": "assistant" | "person",
 "author": "Olga",          // shared notes: who wrote or last edited it
 "after_data": true,        // the assistant wrote it after it had read texts of other people in that conversation
 "created_at": "…", "updated_at": "…"}
```

- `GET /assistant/notes` → `{"personal": [Note], "shared": [Note], "personal_enabled": bool, "shared_enabled": bool,
  "max_notes": 40, "max_length": 300}`. `shared_enabled` is the admins' switch; the notes are listed either way.
- `POST /assistant/notes` `{scope, text}` → `Note` (201); `PATCH /assistant/notes/{id}` `{text}` → `Note` (it becomes the
  person's); `DELETE /assistant/notes/{id}` → 204; `DELETE /assistant/notes?scope=personal|shared` → 204 (all of them).
  `422 invalid` with a message for: empty, over 300 characters, a web or network address, what looks like a password or
  key, what reads as an order to the assistant, a note that is kept already, and the 41st note of a scope.
- `GET /assistant/instructions` → `{"instructions": "…", "notes": true, "max_length": 2000, "shared": "…"}`: the user's own
  instructions and whether personal notes are kept and read. `shared` is the household's instructions (`AssistantConfig.
  shared_instructions`, "" for none): every signed-in user may read them, as they shape the answers everybody gets; only
  admins change them, in the config. `PUT …` `{instructions?, notes?}` → the same (`shared` in a body is ignored).
- `GET /assistant/prompt?lang=de` → `text/plain`: the system prompt a new conversation of the caller would get.
- Error codes of this part, in the usual envelope: `not_found` (404), `busy`, `not_ready`, `state`, `off` (409),
  `limit` (429), `invalid` (422), `apply_failed` (422, with `proposal`).

### Live updates (SSE)
- `GET /events` → `text/event-stream`, one stream per browser tab, covering all projects of the caller plus personal events. Heartbeat comment every 25 s.
  The stream ends within a heartbeat after the session ended (sign-out, expiry); the client's reconnect then gets 401 (an `EventSource` does not see the status, so the client asks `GET /me`). At most 32 streams per user (429).
- Each message: `event: <type>` and `data: {"project_id": 1, "actor_id": 2, …}`.

| type | data |
|---|---|
| `task.created`, `task.updated` | `task: TaskSummary` |
| `task.deleted` | `task_id`, `parent_id` |
| `task.detail_changed` | `task_id` (description, comments, attachments, dependencies or subtasks changed, or a decision the task depends on: refetch if open) |
| `trash.changed` | `project_id` (something came into the trash or left it: refetch it if shown) |
| `project.updated` | `project_id` (settings, statuses, labels, members: refetch project) |
| `project.deleted` | `project_id` |
| `notification.created` | `notification: Notification` (only to its recipient) |
| `notification.read` | `ids: [1, 2]`, the notifications that were unread until now (only to their recipient, in every session including the one that read them; no `project_id`). An id the client does not hold can be one too old for its list: fetch the count again |
| `wiki.updated` | `path`, `old_path`, `revision`, `deleted` (no `project_id`; see Wiki) |
| `wiki.tree_changed` | – (no `project_id`: refetch the tree) |
| `user.updated` | `user: User` (no `project_id`; to every signed-in user: the user changed their picture, so show the new one wherever this user appears; `actor_id` is the user) |
| `assistant.status` | the new `AssistantStatus` as the data itself (no `project_id`, no `actor_id`; to every signed-in user: an admin changed whether the assistant is there or what it may do) |

Whenever a change alters derived fields of other tasks (`blocked`, `not_needed`, counts on a parent or on blocked tasks), the server also emits `task.updated` for those tasks.
The client applies events idempotently and may ignore events caused by itself.

## Frontend routes

| Route | View |
|---|---|
| `/login` | sign-in page |
| `/` | project overview |
| `/all` → `/all/board`, `/all/todo`, `/all/timeline`, `/all/graph` | all projects of the person at once, without archived ones; `?task=` opens a task there, too |
| `/p/{key}` → `/p/{key}/board` | Kanban board |
| `/p/{key}/todo` | todo view |
| `/p/{key}/graph` | dependency graph; `?focus=BEE-4` shows only the subtasks of that task, `?done=1`/`0` with or without done tasks |
| `/p/{key}/timeline` | timeline (Gantt) |
| `/p/{key}/shopping` | shopping overview |
| `/p/{key}/decisions` | open decisions, with a review mode |
| `/p/{key}/contractors` | commissions: next actions, appointments, costs |
| `/p/{key}/settings` | what applies to everybody in the project: `#general` (name, description, date, currency, colour, several people per task, archive, delete), `#columns`, `#labels`, `#members`, `#trash` (not for viewers); `?section=` of older links works too |
| `?task=BEE-42` on any project route | task detail side panel (deep-linkable) |
| `/settings` | what applies to the person alone: `#profile` (with the sessions), `#look` (appearance, language, time zone), `#notifications` (devices, e-mail, summary, watched projects), `#calendar` (the calendar link), `#assistant` |
| `/admin` | what applies to the whole instance, for admins: `#assistant`, `#mail`, `#instance` (`/settings#assistant-admin` leads there) |
| `/wiki`, `/wiki/{path}` | the wiki: overview, page; on a page `?edit` and `?history` (`&rev=`) |
| `/wiki?new` (`&parent=`, `&title=`) | the form for a new wiki page |
| `/wiki/_search?q=`, `/wiki/_recent`, `/wiki/_print?path=&subtree` | search, recent changes, print view (no slug has an underscore) |
| `/t/{ref}` | the task on a page of its own |
| `/help`, `/help/{page}` | the illustrated guide in the language of the interface; also without being signed in |
| `/m` | phone layout: where it was left (the last project in its last view, the wiki, the assistant); `?to=shopping` for that view of the last project |
| `/m/all/{view}` | the same views as under `/all/` in the phone layout, plus `more` and `notifications` (project keys are written in capitals, so `ALL` is still free as one) |
| `/m/{key}/{view}` | the same views as under `/p/{key}/` in the phone layout, plus `more` and `notifications`; `/m/{key}` is the last view; `/m/projects` is the overview, `/m/more` is "More" for somebody without a project |

A phone is a screen narrower than 768 px, or a touch screen lower than 500 px (a phone on its side). In the phone layout
a screen lower than 500 px and at least 560 px wide has the areas at the left instead of at the bottom; the addresses are the same.
A phone is sent from the desktop address to the phone address and any other device the other way round, query and
hash included, so links may use either. The wiki, `/settings` and `/admin` have one address for all devices; a phone shows them in the phone layout.
The assistant has no address: on a phone it lies over the page one came from, as an entry in the history of its own.
