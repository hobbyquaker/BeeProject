# BeeProject overview

A lean project management tool for **private projects**: DIY, renovating a house, hobbies, planning an
event such as a wedding or a birthday party.
Commercial work and customer projects are not in focus; the "team" is a household or a few friends.
In the spirit of the classic agile trackers but without Scrum:
tasks with subtasks and dependencies, a Kanban board, a todo view that says what to do next,
several projects, sign-in through OIDC. One Go binary with an embedded SvelteKit SPA and SQLite.

- **Getting it running:** [../README.md](../README.md) and [deployment.md](deployment.md).
- **Architecture and API:** [api.md](api.md). **The assistant:** [assistant.md](assistant.md).

## Features

**Projects and users**
- Several projects, each with a key (`BEE`); tasks are `BEE-42`.
- A project may have a target date (the wedding day, the move), shown as a countdown and in the timeline.
- A project has a colour from a palette of ten quiet pastels, chosen by its owners.
- A project can be duplicated as a template for the next time, archived ones too: everything in the copy is open again, and
  the dates can move along to a new target date.
- Settings are in three places: one's own, the project's, and the administration of the whole instance for admins.
- Sign-in only through OIDC; users are created on first login.
- Project members with the roles owner, member, viewer.

**Tasks**
- Title, description, status, priority (urgent, high, medium, low), one or several
  assignees (shown with their pictures; a project can limit it to one person per task), labels, planned start and
  due date. The actual start is recorded when a task goes to in progress.
- Subtasks are full tasks, one level deep. Where a subtask stands alone (lists, search, notifications) it is shown as
  "Parent: Subtask". A task with subtasks takes its status from them: done when all are done, in progress as soon as
  one has begun.
- Repeating tasks: every week, 2 weeks, month, 3 months, 6 months or year. Ticking one off makes the next one, with its
  checklists, shopping list and subtasks open again and the due date moved on.
- Dependencies ("blocked by"), also across projects; cycles are refused.
- Comments and an activity log. File attachments.
- A deleted task can be brought back with everything on it: at once with undo, or for 30 days from the trash in the project's
  settings.
- Decisions: a question with options on a task, decided later, with the rationale kept. A task can wait for a
  decision, its own or another task's, whatever is chosen. Or it depends on an option: it waits for the decision, goes ahead when
  its option is chosen, and is not needed when another one is. Such a task is struck out, left out of what to do next and of the planned costs, never deleted, and back when the decision changes.
- Commissions: planning to hire or book a service provider for a task (a tradesperson, a caterer, a venue),
  from finding one over quotes to the appointment (with a time, if there is one) and payment, with part payments such as a deposit. Booked work
  can become a subtask of its own, so that other tasks can wait for it.
- Shopping lists: things to buy for a task, with link, quantity, price and state. A project's list also opens without a
  connection once it was seen on the device, and can be ticked off; the ticks are sent later.

**Markdown**
- GitHub Flavored Markdown in descriptions and comments: tables, highlighted code, task lists
  with clickable checkboxes.
- Editor with two modes, WYSIWYG for non-technical users and markdown source with preview, toolbar and shortcuts;
  images by drag and drop or paste.

**Wiki**
- One wiki for the whole instance: markdown pages in a free tree, versioned with git inside the binary, history with
  diff and restore, full-text search, links between pages and tasks, print view for PDF, mirror to a git remote.

**Views**
- Board: Kanban with status columns, drag and drop, filters (assignee, label, priority, text).
  Default columns Idea, To be refined, Ready, In Progress, Done; adjustable per project, each with
  a category (backlog, ready, active, done). Subtasks are cards of their own, named "Task: Subtask", in the
  column of their status, and stand in for their task's card; a switch shows the task's card instead, with its
  subtasks listed on it (their status changeable right there) or only counted. New tasks are added at the top of a
  column; cards move by drag and drop or with the keyboard. A card shows how far the checklists in the description
  are ("3/19 done").
- Todo view per project: what to do next, ranked by priority and dependencies (rules in api.md),
  with a "mine" filter; above it the open decisions that hold tasks up; blocked tasks listed below with what they wait for, and work that only waits for a
  service provider in a group of its own.
- Dependency graph per project, with a focus on one task: its subtasks and their order, drawn by dragging from
  card to card. A decision is a fork: a branch for each option leads to the tasks that hang on it, and a line from the decision itself to what waits for it either way, dashed while it is open;
  the chosen branch is solid, the others fade. An option can be chosen right there.
- Timeline (Gantt-like) per project: bars from the planned or actual start to the due date, with dependency arrows.
- All projects at once: the board, the todo view, the timeline and the dependencies also show the tasks of all one's
  projects together, each marked with its project's colour and key. Projects can be switched off there. The board lays the
  columns of the same name together, and moving a card changes the status in its own project; the timeline has a group with
  its own target date for each project, and the graph a frame, so that dependencies between projects show.
- Shopping overview per project: what to buy next (in the todo order of the tasks) and what it costs.
- Open decisions per project, with a review mode to go through them one by one.
- Contractors per project: what to do next about tradespeople, upcoming appointments, and the project's costs
  (materials and contractors) at a glance.
- Task detail as a side panel with its own URL.

**Comfort**
- Live updates (SSE), command palette (Ctrl+K) with search and shortcuts, in-app notifications,
  dark and light mode, German and English.
- Profile pictures: from the identity provider, or uploaded and cropped in BeeProject.
- An own phone layout (installable as a PWA): project, wiki, assistant and the rest as tabs at the bottom, the
  project's views in a bar at the top; todos to tick off, shopping lists, decisions, quick capture, and the board with
  one column at a time.

**Branding**
- A funny comic-style bee with a project management reference; logo, favicon set, app icons,
  link preview image.

**The assistant** (once an admin has set up a provider; [assistant.md](assistant.md))
- A chat beside the page that knows what is open: answers questions about the projects, suggests changes as cards to
  apply and undo (tasks, bookings, service providers with their public details …), looks at attached photos, PDFs and text
  files (a quote, a receipt, a wall) and files them on a task, keeps short notes, and can search the
  web and read the wiki where that is switched on.

**Watching and e-mail**
- Watch tasks or whole projects; bundled e-mail notifications with a configurable period; an optional daily or
  weekly summary of one's open tasks.
- Notifications on the phone and in the browser (Web Push), switched on per device; on an iPhone in the installed app.

**Calendar**
- A personal link to subscribe to in the calendar on the phone or computer: what is due, appointments with service
  providers and the target dates of all one's projects.

**Not included**
- Scrum (sprints, story points, burndown), epics, time tracking.
- Webhooks, integrations, imports from other tools.
- Local password login, multi-tenancy, a native mobile app.
