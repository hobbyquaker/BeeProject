# Changelog

All notable changes to BeeProject. Versions follow [semantic versioning](https://semver.org/); the database is
migrated automatically when a newer binary starts.

## 1.3.0 (2026-12-25)

### Tasks that repeat
- A task can repeat: every week, every 2 weeks, every month, every 3 or 6 months, every year (*Repeat* in the task). When it
  is ticked off the next one is made at once, with the same people, labels, description, shopping list and subtasks, all
  open again. The message says when it is planned for, and undo takes it back. A small sign on cards and in lists marks
  such a task; *never* ends the repetition.
- The next date is counted from the due date, not from the day the task was done: what is due on the 1st stays due on the
  1st, and dates that have gone by are skipped. Without a date it is counted from the day it was done.
- A task with subtasks comes back when the last of them is done. Subtasks do not repeat on their own.
- The assistant can set a repetition and knows about it.
- For users of the API: tasks have `repeat` and `repeat_next`; the history has the kind `repeat_changed`.

### Labels
- Subtasks have the labels of their task automatically: on their cards, in the filters of the board and the timeline, and in the
  numbers in the project settings. A label added to the task or taken off it follows at once. In the subtask they stand
  below its own labels, with the task they come from, and are changed there.
- For users of the API: every task has `inherited_label_ids` beside `label_ids`.

### Trash
- A deleted task can be restored. *Delete* no longer asks first: the message that the task was deleted offers *Undo*. Later it is
  in *Project settings → Trash*, with who deleted it and when, for 30 days; there it can be restored, or deleted for good by owners.
- Everything on the task comes back: subtasks, comments, files, shopping list, decisions, bookings, dependencies and the
  repetition. While it is in the trash it is nowhere else, and nothing waits for it.
- For users of the API: `GET /projects/{id}/trash`, `POST /trash/{id}/restore`, `DELETE /trash/{id}`, the event `trash.changed`.

### Shopping without a connection
- The shopping list works where there is no reception: once it has been opened on a device, it opens there without a
  connection too, shows what was last seen, and things can be ticked off. A quiet line says so. The ticks are kept on the
  device and sent when the connection is back while the app is open, or the next time it is opened.
- If somebody else changed the same thing meanwhile, the later change counts. A tick that did not count is shown on the
  list until it is dismissed.
- Everything else needs a connection. Started without one, the app says so and leads to the shopping lists it has.
- What a device keeps is removed on signing out. Without a connection signing out is refused with a message, because
  the session would go on.

### Calendar
- What is due shows up in the calendar on the phone or computer. *Your settings → Calendar* makes a personal link; on iPhone,
  iPad and Mac a button adds it to the calendar, elsewhere it is pasted there. It shows your open tasks with a due date and
  those nobody has taken, appointments with service providers and the target dates of your projects; other people's
  tasks can be switched on, the other two off.
- Whoever has the link can read these dates. It is shown once, and can be replaced or turned off at any time.
- Behind a reverse proxy, keep `/calendar/` out of the access log: see [docs/deployment.md](docs/deployment.md#the-reverse-proxy).

### Appointments with service providers
- An appointment can have a time: "Tuesday, 14:00", or from 8:00 to 12:00. It is optional; without one the appointment is for the
  whole day as before. The time stands wherever the appointment does, also in the e-mails, and on the same day it decides the order.
- In the subscribed calendar such an appointment is at its time, for an hour if nobody said how long. It is shown in the time zone
  of your settings.
- The assistant can enter the time when it plans a booking.
- For users of the API: bookings have `appointment_start_time` and `appointment_end_time`.

### Notifications on the phone
- BeeProject can let you know on the phone, at once: *Your settings → Notifications → Notify me on this device*. It says which task
  and what happened, on the lock screen too, and a tap opens the task. What somebody wrote in a comment is not shown there.
- On an iPhone or iPad (iOS 16.4 or newer) it works in the app on the home screen; Android and desktop browsers do it in a
  tab as well.
- You choose what you are told about, separately from e-mail, which stays as it is. What you do yourself is never
  announced, and what somebody does to a task in one go is one notification.
- The settings list your devices. Signing out ends the notifications on that device, "sign out everywhere" on all of them.
- For whoever runs it: there is nothing to set up, but the server has to reach the push services of Apple, Google, Mozilla
  and Microsoft, and the address has to be `https` ([docs/deployment.md](docs/deployment.md#notifications-on-the-phone)).

### Projects
- A project can be duplicated: last year's birthday becomes the plan for this one. *Duplicate project* is in the menu of a
  project on the overview, archived ones included, and in its settings. The new project has the same tasks with subtasks,
  checklists, labels, people and dependencies, the decisions and the shopping lists, all of it open again. Dates stay behind, or
  move along to a new target date. Tasks that repeat go on repeating, and are there once, however often they were done.
- The numbers of open tasks beside the projects, in the sidebar and in the phone's project switcher, are up to date at once.

### Phone
- The button of "There is a new version" also works while a task, a sheet, a menu or a dialog is open; before, the tap went to
  what lay under it. And "Undo" in a message beside an open dialog no longer closes the dialog.
- Board: on a busy phone, a tap on a column's name could end on a column beside it. It ends on the one that was tapped.
- On its side, the project's views and the other buttons at the top stand a little lower, away from the edge of the screen where
  an iPhone may keep a tap for itself, and react over a larger area.

### Assistant
- The assistant's mark is a small bee instead of the sparkles.
- A "+" beside the assistant's input attaches pictures, PDFs and text files to a message. On a phone it offers the camera
  directly; on a computer files can also be dropped on the panel and pictures pasted. The assistant reads them (the photo of a
  quote becomes a booking with its price, a receipt becomes shopping items) and can file them on a task, as a card with
  undo like every other change.
- Attached files belong to the person who sent them and are deleted with the conversation. They go to the AI provider; photos
  without the place and time they were taken.
- For admins: with OpenRouter or a server of your own, a new switch at the provider says whether its model can look at
  pictures. It is on for OpenRouter and off for others; without it there is no "+".

### Look
- The lettering of the logo in the dark theme is orange and honey instead of honey and cream.

## 1.2.0 (2026-12-25)

### Tasks
- A task can be assigned to several people. Everybody assigned finds it under "Up next" and in their summary, is
  notified and watches it; cards, lists and the timeline show up to three pictures and how many more there are.
  Of somebody without a picture one initial shows where the next picture lies over it.
  Filters by person find a task through any of its people, and the timeline grouped by person has a group for what
  people do together. The assistant can assign several people too.
- Owners can limit a project to one person per task (project settings, *Several people per task*). Tasks that already
  have several people keep them.
- A task with subtasks takes its status from them: done when all of them are done, in progress as soon as work on one has
  begun, otherwise as far as the least advanced one. Its status cannot be set by hand any more; the task says so, and
  its history shows when the subtasks moved it. "Up next" and the board offer no "start" or "done" on such a task.
  Existing tasks are brought in line when the new version starts: a task that was marked as done with open subtasks is
  open again.
- A new subtask starts in the first column, also when its task is in progress. Only the first subtask of a task starts
  where the task stands, so that the task stays there too; if the task was done, it is in progress again.
- "Up next" shows a ready subtask even if another subtask of the same task is still an idea.
- German mails say "Teilaufgabe" for a subtask, like the interface.
- For users of the API: setting the status of a task with subtasks is refused with the code `status_from_subtasks`.
- For users of the API: `assignee` is now the list `assignees`; `assignee_ids` sets it, and `assignee_id` still works
  as short for one person. The history's `assignee_changed` carries lists of names.

### Help
- A short illustrated guide, German and English, for people who have never used a tool like this: what it is good for
  and the few moves that matter, the assistant included. In the app under *Help* (account menu, on the phone under
  *More*), and in the repository under [docs/guide](docs/guide/en/README.md).

### Tasks that depend on a decision
- A task can depend on an option of a decision: "Hire the tiler" is only needed if "Tiles" is chosen. It is set in the
  task's dependencies (*Only needed if*) or on the decision itself, where every option lists the tasks that hang on it and takes
  new ones. Several options of one decision mean "one of these".
- A task can also wait for a decision whatever is chosen: "Paint the walls" once it is clear which tiles. The decision may be on the task
  itself: first decide how, then start. Where it is on another task, the dependency can be narrowed to one option later.
- What a task waits for is made right there: under *Dependencies*, "Add" is one line that finds tasks and open decisions and makes
  what is not there yet. A title and Enter is a new task, a question ending in "?" a new decision; its options are
  typed one after another in the same place. *Holds up* makes a new task the same way.
- While the decision is open, the task waits for it, and says so on its card, in "Up next", in the timeline and in the summary. "Up
  next" begins with the decisions that hold something up.
- When its option is chosen, the task can go ahead, and who has it is notified. When another one is chosen, it is **not
  needed**: struck out, out of "Up next", no longer counted in the planned costs or for its task's status, and it holds nothing up.
  It is never deleted or moved by itself; the task offers to delete it or to keep it as needed anyway. Changing or
  reopening the decision brings it back.
- In the dependencies a decision is a fork with a branch for each option: dashed while it is open, then the chosen branch solid and
  the others faded. Pointing at it shows everything that hangs on it, and an option can be chosen right there. It works for a
  project, for one task, and for all projects, and changes by others show at once.
- The shopping overview lists the things for such a task under "Not needed"; the list for the shop leaves them out.
- Quotes and planned bookings of a task that is not needed show up as "still to turn down" and "not needed after all?".
- The assistant plans alternatives this way: the question as a decision, and what follows on the option it belongs to. It
  does not count a task that is not needed as open work. A task that is needed either way waits for the decision as a whole.
- Deleting an option or a decision says how many tasks depend on it; they stay and are ordinary tasks again.
- For users of the API: `POST` and `DELETE /tasks/{id}/option-dependencies` and `/tasks/{id}/decision-dependencies`; `task_waits` when a
  decision is created; tasks carry `waiting_decisions`, `not_needed` and
  `subtask_not_needed_count`, and `blocked` is also true while a task waits for a decision; `subtask_count` leaves out subtasks that are
  not needed; `GET …/todo` and `…/graph` have `decisions`.

### All projects at once
- *All projects* in the list of projects (on the phone in the project switcher) shows the tasks of all your projects
  together: on the board, under "Up next", in the timeline and in the dependencies. The number of a task stands on its project's colour, cards have a small tab in
  it, and the projects above the view can be switched off and on; the choice is remembered in the browser.
- The board lays the columns with the same name together. Moving a card changes its status in its own project; where that
  has no such column, it takes the first of the same kind and says so. The order within a column is set on the project's board.
- The timeline has a group for each project with its own target date; it can be grouped by person or status instead.
- The dependencies draw a frame around each project, and arrows from one project to another stand out.
- Adding a task there asks for the project.
- The link to the overview is called *Overview* now. Outside a project (wiki, settings, overview) the sidebar and the top bar
  no longer show the project one came from.
- For users of the API: `GET /tasks`, `/todo`, `/graph` and `/timeline` answer for all of one's projects, and
  `GET /projects?details=true` includes columns and labels.

### The phone on its side
- Turned on its side, the phone shows Project, Wiki, Assistant and More at the left edge instead of at the bottom, so that
  the height is left for the content.
- The board shows two columns side by side there, on wider phones three, each under its name; a swipe goes on by whole columns.
- Dialogs, the search and the choice of a date use the whole height, and the timeline's controls fit into one line.
- In Firefox the areas and the "+" come back when a sheet is closed with Escape while typing.
- A tablet no longer changes to the phone layout when a task is opened from the search while the keyboard is on the screen.
- Everything around the view is smaller there: a lower top line, a narrower menu, and the view's own controls in one line, with
  the projects of *All projects* and the legend behind a button. A view gets more than three quarters of the height, and it
  goes down to the edge of the screen; before, phones with a gesture bar kept an empty strip there.
- The timeline shows about twice as many rows there: its scale takes two low rows, "today" and the target date stand inside
  it, and the rows are lower.
- The dependencies start at a size one can read, laid out for a wide and low screen, and nothing lies over them any more.
- A decision has its buttons at the top on its side, and the assistant's field begins with one line.

### The board
- Subtasks are cards of their own from the start, on the desktop and on the phone, and a task with subtasks is no
  longer a card beside them: its name stands on theirs ("Bathroom: Buy tiles"). Whoever has chosen another view keeps
  it; the switch at the top right still offers the subtasks on their task's card, or only their number.
- The menu of such a card ("Move" on the phone) says how far the task is, opens it, and adds another subtask to it.
- A subtask's card says "Waiting" when its task waits for another one, and the filters for people, labels and
  "Blocked" also look at the task: a subtask nobody has taken counts as its task's.
- A subtask's card no longer says "Waiting" when its task only waits for one of its own subtasks, or for something that
  itself waits for this subtask.
- Fixed: the pictures of several people stood side by side; they overlap now and leave more room for the title.
- Fixed: the "…" button of a subtask's card covered the first picture when several people are assigned.
- Cards show how far the checklists in a task's description are: "3/19 done", on the board, on the phone, and in "Up
  next". The number follows at once when somebody ticks a box. Boxes in quoted text, in code and in comments do not
  count.
- For users of the API: `open_blocker_ids` on every task says which tasks it is still waiting for.
- For users of the API: `checklist_count` and `checklist_done_count` on every task are the tick boxes of its description.

### Service providers
- Ticking a task off also asks about its open quotes and offers to mark them as turned down. With somebody booked it stays
  one question, and the quotes are a box to tick. Undo opens them again.
- "What to do next" under *Service providers* no longer asks to accept or chase a quote for a task that is done; it says
  who is still to be turned down.
- A booking that was only planned when its task was finished no longer asks to find somebody: the overview asks whether nobody
  was needed after all, and offers to remove it.
- The assistant no longer suggests accepting or chasing quotes for work that is finished.
- For users of the API: on a finished task `next_actions` has `turn_down` for open quotes and `drop` for planned bookings.

### Settings
- Settings are in three places now, and each says whom it applies to: *Your settings* (only for you), *Project
  settings* (for everybody in the project) and the new *Administration* (for everybody who uses this BeeProject; only
  admins see it). All three are in the account menu and look alike: the sections at the side, on the phone a list to
  choose from. Old links keep working.
- The assistant's setup moved from the personal settings to the administration. New there: whether e-mail can be sent,
  what is waiting and why, and what this installation is (version, address, sign-in, admins).
- Projects have a colour: owners choose one of ten quiet pastels in the project settings. The project list and the
  switcher show it. A project without a choice gets a colour by itself.
- For users of the API: `color` of a project takes the keys of the palette only; `GET /instance` is new, for admins.

### The assistant
- The assistant sees the whole entry of a service provider, the e-mail address included: it can say how to reach somebody
  and knows what is missing. These details go to the AI provider when it reads them; the text about what leaves the
  system says so. E-mail addresses of the people who use BeeProject still never do.
- Fixed: a conversation was "too long" after a few questions with web research. A conversation has no end now.
  When its record at the provider has grown long (300,000 tokens, or 100,000 after a rest of more than five
  minutes, when the provider would charge almost the full price to read it again), it goes on by itself with the
  questions, the answers and their sources, and looks details up again when it needs them. The chat shows one quiet
  line. Conversations that had hit the old limit simply continue.
- Pages read on the web are cut at about 6,000 words (8,000 tokens, before: 20,000). New settings for admins next to
  "Searches per answer": pages per answer, and how much of a page is read.
- Whatever goes wrong comes with a button that resolves it: "Continue", "Send again", "Continue in a new
  conversation" (which takes the conversation's texts along), "Open settings" for admins. Nothing tells anybody to
  start over.
- The usage shows what the last answer cost and did on the web (tokens, searches, pages read), and how much is sent
  along with every question.

## 1.1.1 (2026-12-24)

The first version published on GitHub. Nothing changes in how BeeProject works.

- The source is at <https://github.com/hobbyquaker/BeeProject> (the Go module is named after it); every version
  tag there publishes the container image `ghcr.io/hobbyquaker/beeproject` for amd64 and arm64 and a release with
  the Linux binaries and their checksums.
- `docs/deployment.md` is a general guide now (container, systemd, reverse proxy, OIDC, e-mail, backups, the wiki
  mirror, known limits), with files to copy in `examples/`. The assistant's handbook reads this version.
- Fixed: the container image builds again (since 1.1.0 the build lacked the documents the assistant's handbook
  reads), and it is cross-compiled, so the arm64 image needs no emulation.

## 1.1.0 (2026-12-23)

### The assistant
- An AI assistant in a side panel (full screen on the phone), off and invisible until an admin has set up a
  provider: Anthropic, OpenAI, OpenRouter or an OpenAI-compatible server. One key for the whole instance.
- It reads what the asking person may see (tasks, the "up next" order and its reasons, shopping, decisions, service
  providers and bookings, costs, the wiki) and proposes changes as cards with Apply, Discard and Undo; it never
  deletes. Write access is a setting: off, with confirmation, or always allowed. Wiki access is a switch.
- It can create and complete service providers; contact details need a source.
- Web research through the provider's own tools (Anthropic), behind a switch that is off by default; a conversation
  that has used the web asks before every change.
- Memory: personal and shared notes and instructions, visible and editable in the settings.
- Conversations are kept per person and survive reloads and restarts.
- A new instance role: admins, named in `BEE_ADMINS`.

### Phone
- The bottom tabs are the areas Projekt, Wiki, Assistent and Mehr; a project's views are in a swipeable bar at the top.

### Fixed
- Links with a `#fragment` end at their target after signing in, also in Firefox; links to a section of a task wait
  for slow data.
- A conversation with the assistant no longer breaks when the prompt, the tools or a setting change under it.

## 1.0.0 (2026-12-23)

The first version.

### Projects and people
- Several projects, each with a short key (`BAD-12`), an optional day it is all for (countdown, line in the
  timeline), a currency, and members with the roles owner, member and viewer.
- Sign-in through OpenID Connect only; users are created at their first sign-in. A development sign-in for local
  use (`BEE_DEV_AUTH`).
- Profile pictures: from the identity provider, or uploaded and cropped in BeeProject.

### Tasks
- Title, markdown description, status, priority, assignee, labels, planned start and due date; the actual start is
  recorded when work begins.
- Subtasks (one level), dependencies also across projects (cycles are refused), comments with mentions, files,
  an activity log. A subtask that stands alone is named "Parent: Subtask" and is found by its parent's name.
- An editor with two modes everywhere: as the text looks (default) and as markdown source, with pictures by drag
  and drop or paste. Markdown stays the stored format.

### Views
- Board with the statuses as columns, drag and drop (also with the keyboard), filters; subtasks listed in the
  cards with their status changeable there, as cards of their own, or off; new tasks at the top of a column.
- "Up next": what to do now, ranked by priority, dependencies and due dates; what waits, and what waits for a
  service provider, listed apart.
- Timeline with bars to drag; a task as a side panel or a page of its own.
- Dependency graph of the project, or of one task: only its subtasks, whose order can be drawn there from card to card.
- A phone layout of its own, installable as an app: tasks to tick off, shopping, decisions, quick capture, the board.
- Command palette, live updates in every open browser, in-app notifications, light and dark theme, German and
  English.

### Watching and e-mail
- Watch a task or a whole project and hear of what changes there; creating a task, being assigned to it, commenting
  on it and being mentioned in it start a watch on their own, and ending one is remembered.
- E-mail, when a mail server is configured (`BEE_SMTP_*`): one mail per person for everything that came up within a
  period of their choice (at once, 15 minutes, 1 hour, 4 hours) and was not read in the app meanwhile, grouped by
  project and task; an optional daily or weekly summary of one's next tasks, what is due and what waits. German and
  English, an unsubscribe link in every mail, `beeproject test-mail` to try the server.

### Planning around the tasks
- Shopping lists on tasks with link, quantity, price and state, and a project overview of what to buy next.
- Decisions: a question with options and prices on a task, a list of the open ones and a review to go through them.
- Service providers and bookings: quotes, appointments, part payments such as a deposit, and the project's costs
  from materials and bookings. A booking needs no title of its own and can become a subtask that others wait for.

### Wiki
- One wiki for the instance: markdown pages in a free tree, versioned with git inside the binary; history with diff
  and restore, full-text search, links between pages and tasks, a print view, an optional push mirror to a git remote.

### Operation
- One static binary with the web interface embedded, SQLite, one data directory.
- `Dockerfile` (static binary, unprivileged user, health check) and `compose.example.yml`.
- Licence: AGPL-3.0-only. `BEE_SOURCE_URL` puts a link to the source into the account menu. The
  copyright notices and licence texts of everything that is built in go along with it: "Licences" in the account menu
  and on the phone, `/licenses.txt`, `beeproject licenses`, and in the image.
- `beeproject seed`: demo data for trying it out, for development and for tests.
- End-to-end tests (`make e2e`): 27 paths through the interface against the built binary, in Chromium and Firefox.
- Security: sessions in HttpOnly cookies with only their hash stored, ending 30 days after the sign-in, and "sign out
  everywhere"; an origin check on every change, a
  Content-Security-Policy, uploads served so that nothing in them can run, markdown sanitised twice.
- How to run it: `docs/deployment.md`.
