# Features

One folder per feature. The shell mounts these components by name, so a feature changes its own files and never
the shell:

| File                                                                 | Mounted by                                        |
| -------------------------------------------------------------------- | ------------------------------------------------- |
| `projects/NewProjectDialog.svelte` (open state: `ui.newProjectOpen`) | `(app)/+layout.svelte`                            |
| `task/TaskPanel.svelte` (prop `ref: string`)                         | `(app)/p/[key]/+layout.svelte`, inside the Drawer |
| `palette/CommandPalette.svelte` (open state: `ui.paletteOpen`)       | `(app)/+layout.svelte`                            |
| `notifications/NotificationBell.svelte`                              | the top bar                                       |
| `shortcuts/Shortcuts.svelte` (renders nothing visible until needed)  | `(app)/+layout.svelte`                            |

## Sections of the task panel

The task panel (`task/TaskView.svelte`) mounts what other features show on a task:

| File                                 | Section       |
| ------------------------------------ | ------------- |
| `shopping/TaskShoppingList.svelte`   | Shopping list |
| `decisions/TaskDecisions.svelte`     | Decisions     |
| `contractors/TaskCommissions.svelte` | Bookings      |

A section is one file; the panel's code stays as it is. The deal:

- Props: `taskId` and `heading` (default true). The panel draws title, count and folding itself and passes
  `heading={false}`: leave out your title, keep sums and buttons.
- The component is mounted while the task has entries of its kind (open or not), or after the user asked for it in
  the "Add" row. Then the panel focuses the first input in it, or clicks its first button: in an empty list that must
  be the one that adds an entry.
- Load and refresh by yourself (`task.detail_changed`). Read the id by value (`const id = $derived(taskId)`), or a
  store built from it starts anew with every change of the task.
- Handle Escape yourself (with `stopPropagation`) while a form is open, so the panel stays open.
- `currentProject` is the task's project.

## Phone layout (`mobile/`)

A project view has two addresses, `/p/KEY/view` and `/m/KEY/view` (`mobile/layout.ts`). `PhoneSupport` sends every
navigation to the one for the device, so keep writing links with `projectHref()` and `taskPanel.href()`.

- A **new project view** must be reachable on the phone too: add its name to `SHARED_VIEWS`, and a route
  `routes/(app)/m/[key]/<view>/+page.svelte` that mounts the desktop view (see `timeline`) or one made for the phone.
  "More" lists it by itself from `allProjectViews`.
- A phone view tells the frame what its "+" does and what to load again when the page is pulled down:
  `$effect(() => frame.onFab({ label, run }))`, `$effect(() => frame.onRefresh(() => list.reload()))`.
- `SwipeRow`, `swipeable()`, `Tick` (44 px and more), `ConnectionBar` can be reused. In a sheet or a full-height panel
  use `bottom: var(--keyboard, 0px)`: on iOS the keyboard covers the page (Dialog and Drawer do it already).
- On its **side** (`phone.lying`, the variant `lying:`) a phone has about 360 px of height: a view gets one line for its controls
  (`PageHeader` and `Toolbar` do that by themselves; a row of your own takes the class `bee-bar`), and the page reaches down to the
  edge of the screen. What must stay clear of the home indicator keeps `--safe-bottom` itself: `lying:pb-safe` on what scrolls,
  `bottom: calc(… + var(--safe-bottom))` on what floats.
- The **wiki** belongs to no project and keeps its address on every device (`sameInBoth`); the app layout puts the phone frame
  (`PhoneFrame`) or the desktop shell around it. A view that must know asks `inPhoneFrame()`, a context, so while it is
  created. `onFab` takes an `icon` where the button is not a "+" (the pencil on a wiki page).

## All projects at once (`all/`)

`/all/<view>` (on the phone `/m/all/<view>`) shows a view for all projects; `ALL_VIEWS` in `components/shell/nav.ts` says which ones can.
The view is the project's own component with the prop `all`, inside `AllProjects`, which loads the projects and hosts the task panel.

- There is no open project in such a view (`currentProject` is that of the task in the panel). A component that shows a task asks
  `projectOf(task.project_id)`, `statusOf(id)`, `labelOf(id)` and `canEditIn(projectId)` from `stores/allProjects`; they work in a project, too.
- `TaskMark` instead of `TaskRef`: in these views the ref stands on the project's colour. `inAllProjects()` tells a component where it is.
- `projectFilter` is the choice of projects, the same in all these views; `newTaskProject` the project a new task goes to.
- The board's part is in `board/merged.ts`.

## Tasks that depend on a decision (`decisions/need.ts`)

A task can be needed only if an option of a decision is chosen (`depends_on_options`), or wait for a decision whatever is chosen
(`depends_on_decisions`; also one on the task itself). The server says how things stand: `task.waiting_decisions`
and `task.not_needed`.

- Wherever a task is listed, strike it out with `isOver(task)` (done or not needed) instead of asking for the category `done`, and show
  `<NotNeeded reason={task.not_needed} />` beside it. The sentences are `waitText()` and `notNeededText()`.
- What is not needed is nobody's work: leave it out of lists of what to do, of sums and of what is late.
- `task.blocked` is also true while a task waits for a decision; `open_blocker_ids` has only tasks. A subtask inherits both from its
  task: `waitingFor()` in `board/model.ts`.
- In the graph, decisions and options are nodes with negative ids (`graph/decisions.ts`): ask `isTask(id)` before taking an id for a task's,
  and `sizeOf(id, card)` for its size. What waits whatever is chosen hangs on the decision's own node; `dependentsOf(d)` has all.
- `TaskPicker` finds tasks and, with `decisions`, open decisions, and makes new ones from what was typed (`oncreate`): the first match by
  title is what Enter takes, else the new one; `preferNew` turns that round.

## The person's own settings (`settings/`)

`/settings` is one page of sections, the same address on every device (`sameInBoth`; e-mails link to it, also to
`/settings#notifications`). A new topic is a component with a `SettingsSection`, added in `SettingsPage.svelte`.

- `settings.value` is what the server has (`GET /me/settings`), loaded after the sign-in; `settings.update({ … })` shows a
  change at once, saves it, and puts it back with a message when that fails.
- Switch the language with `setLocale()`, not `i18n.set()`: the e-mails follow.

## Watching (`watch/`)

`TaskWatch` (the task panel's head), `ProjectWatch` (the top bar), `watchProject()`. Notifications of the kind `changed` are
worded by `describe()` in `task/activity.ts`: a new activity kind needs its sentence there and nowhere else.

## The assistant (`assistant/`)

Everything is invisible until `assistant.ready` (an admin has set up a provider). The panel (`AssistantPanel`, fetched when it is
first opened) stands beside the page in the desktop shell and over it in the phone frame (`AssistantHost`).

- A **button where a question arises**: `<AskButton label={…} question={…} />` asks at once, without `question` it opens the
  input. With `wiki` it only shows while the assistant may read the wiki. From code: `assistant.ask('…')`.
- What the assistant is told about the page is in `context.ts` (project, view, open task or wiki page, unsaved text from the drafts),
  and the same is shown above the input. A view with an **editor of its own** adds its draft there.
- All state is in `chat.svelte.ts`; `logic.ts` builds the conversation from the server's numbered events, so any stream may
  start anywhere. A new kind of operation in a proposal needs its sentence in `proposal.ts`; the words of a tool come from the server.
- `SidePanel` (`components/shell`) publishes its width as `ui.sidePanel`; what is fixed to the right edge (Drawer, Toaster) keeps
  clear of it. A Drawer does not close when one clicks or types in the panel.
- `npm run dev:mock` has an assistant that answers by keyword (`dev/mock-assistant.ts`).
