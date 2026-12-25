<script lang="ts">
	/**
	 * The Kanban board of the open project: one column per status, cards that can be dragged
	 * (mouse, finger, keyboard), filters kept in the URL, and live updates from the task cache.
	 * Subtasks show as cards of their own (instead of their task's card), in a list on their task's
	 * card, or not at all.
	 */
	import { Plus } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, type Id, type Status, type TaskSummary } from '$lib/api';
	import {
		Button,
		EmptyState,
		ErrorState,
		PageHeader,
		SegmentedControl,
		Skeleton
	} from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { settleStatus } from '$lib/features/contractors/taskdone';
	import { t } from '$lib/i18n/index.svelte';
	import { onLive } from '$lib/stores/live.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { followsSubtasks, newSubtaskStatus, tickTarget } from '../task/status';
	import { changeStatus as setStatus, createBefore } from './actions';
	import { forgetBlockers } from './blockers';
	import BoardColumn from './BoardColumn.svelte';
	import BoardFilters from './BoardFilters.svelte';
	import { setBoard, type PendingCard } from './context';
	import { createDrag, type Moving, type Place } from './drag.svelte';
	import {
		activeCount,
		assigneesOf,
		hasText,
		matchesFilters,
		NO_FILTERS,
		parseFilters,
		writeFilters,
		type BoardFilters as Filters
	} from './filters';
	import { measure, play, type Rects } from './flip';
	import { m } from './messages';
	import {
		buildColumns,
		familyColors,
		groupSubtasks,
		isSamePlace,
		planMove,
		withSubtasks,
		type MovingCard
	} from './model';
	import { createMover } from './moves.svelte';
	import { readView, saveView, SUBTASK_VIEWS, type SubtaskView } from './view';

	const project = $derived(currentProject.project!);
	const projectId = $derived(project.id);
	const statuses = $derived(currentProject.statuses);
	const canEdit = $derived(currentProject.canEdit);

	// ── data ────────────────────────────────────────────────────────────────
	let loadError = $state<unknown>(null);
	const loaded = $derived(tasks.isLoaded(projectId));

	function load() {
		loadError = null;
		tasks.loadProject(projectId).catch((e) => (loadError = e));
	}
	$effect(() => {
		void projectId;
		untrack(load);
	});

	const mover = createMover({
		send: (id, data) => api.tasks.move(id, data),
		apply: (task) => tasks.set(task),
		current: (id) => tasks.get(id),
		settled: (before, after) => void settleStatus(before, after),
		onError: (e) =>
			toast.error(m('board.move.failed'), {
				description: `${errorMessage(e)} ${m('board.move.failedHint')}`
			})
	});

	const all = $derived(tasks.inProject(projectId));
	const columns = $derived(buildColumns(statuses, all, mover.overrides));
	const topLevelCount = $derived(all.reduce((n, x) => n + (x.parent_id === null ? 1 : 0), 0));
	const subtaskCount = $derived(all.length - topLevelCount);

	// ── subtasks: where they are shown ──────────────────────────────────────
	const userId = $derived(session.user?.id);
	let view = $derived<SubtaskView>(readView(userId, projectId));
	const own = $derived(view === 'own');
	const lists = { expanded: new SvelteSet<Id>(), keep: new SvelteSet<Id>() };

	function setView(next: SubtaskView) {
		view = next;
		lists.keep.clear();
		saveView(userId, projectId, next);
	}

	const last: { subtasks?: ReadonlyMap<Id, readonly TaskSummary[]> } = {};
	const subtasks = $derived(
		(last.subtasks = groupSubtasks(statuses, all, mover.overrides, last.subtasks))
	);
	const parentOf = (task: TaskSummary) =>
		task.parent_id === null ? undefined : tasks.get(task.parent_id);
	const NONE: readonly TaskSummary[] = [];
	/** Every card there is, before filtering. */
	const cards = $derived(own ? withSubtasks(columns, subtasks) : columns);
	const accents = $derived(own ? familyColors(subtasks) : new Map<Id, string>());

	// ── filters (kept in the URL) ───────────────────────────────────────────
	const canonical = (f: Filters) => writeFilters(new URLSearchParams(), f).toString();
	let filters = $state<Filters>(parseFilters(page.url.searchParams));
	let written = canonical(untrack(() => filters));
	let urlTimer: ReturnType<typeof setTimeout> | undefined;
	let filterInput = $state<HTMLInputElement | null>(null);
	/** Tasks created here stay visible even if the filters would hide them, until the filters change. */
	const pinned = new SvelteSet<Id>();

	// Back, forward or a link changed the URL: follow it.
	$effect(() => {
		const fromUrl = parseFilters(page.url.searchParams);
		const s = canonical(fromUrl);
		untrack(() => {
			if (s !== written) {
				written = s;
				filters = fromUrl;
			}
		});
	});

	function pushUrl() {
		clearTimeout(urlTimer);
		urlTimer = undefined;
		const url = new URL(page.url.href);
		writeFilters(url.searchParams, filters);
		written = canonical(filters);
		if (url.search !== page.url.search)
			void goto(url.pathname + url.search + url.hash, { replace: true, reset: false });
	}

	function setFilters(next: Filters, opts: { typing?: boolean } = {}) {
		filters = next;
		pinned.clear();
		clearTimeout(urlTimer);
		// While typing, the board filters at once and the URL follows when the typing pauses.
		if (opts.typing) urlTimer = setTimeout(pushUrl, 300);
		else pushUrl();
	}
	$effect(() => () => {
		if (urlTimer !== undefined) clearTimeout(urlTimer);
	});

	const filterCount = $derived(activeCount(filters));
	const filtering = $derived(filterCount > 0);
	const needle = $derived(filters.q.trim().toLowerCase());
	const passes = $derived.by(() => {
		const meId = userId ?? null;
		return (x: TaskSummary) =>
			!filtering ||
			pinned.has(x.id) ||
			matchesFilters(x, filters, {
				meId,
				// With cards of their own, every card speaks for itself.
				subtasks: own ? undefined : subtasks.get(x.id),
				parent: parentOf(x),
				known: tasks
			});
	});
	const visible = $derived.by(() => {
		if (!filtering) return cards;
		const out = new Map<Id, TaskSummary[]>();
		for (const [id, list] of cards) out.set(id, list.filter(passes));
		return out;
	});
	/** The visible cards of tasks: what a task can be dropped between. */
	const visibleTops = $derived.by(() => {
		if (!own) return visible;
		const out = new Map<Id, TaskSummary[]>();
		for (const [id, list] of visible)
			out.set(
				id,
				list.filter((x) => x.parent_id === null)
			);
		return out;
	});
	const cardCount = $derived([...cards.values()].reduce((n, l) => n + l.length, 0));
	const visibleCount = $derived([...visible.values()].reduce((n, l) => n + l.length, 0));
	const hasUnassigned = $derived(
		[...cards.values()].some((l) => l.some((x) => assigneesOf(x, parentOf(x)).length === 0))
	);

	// ── moving cards ────────────────────────────────────────────────────────
	let root = $state<HTMLElement>();
	let announcement = $state('');

	const isSubtask = (id: Id) => tasks.get(id)?.parent_id != null;

	/** The column of a card and its index among all visible cards there. */
	function whereIs(id: Id): Place | null {
		for (const [statusId, list] of visible) {
			const index = list.findIndex((x) => x.id === id);
			if (index >= 0) return { statusId, index };
		}
		return null;
	}
	/** The same for moving: a task has a place among the tasks, a subtask only a column. */
	function locate(id: Id): Place | null {
		const at = whereIs(id);
		if (!at) return null;
		return {
			statusId: at.statusId,
			index: isSubtask(id) ? 0 : (visibleTops.get(at.statusId) ?? []).findIndex((x) => x.id === id)
		};
	}
	function find(id: Id): TaskSummary | null {
		for (const list of cards.values()) {
			const hit = list.find((x) => x.id === id);
			if (hit) return hit;
		}
		return null;
	}
	const sizeWithout = (statusId: Id, without: Id) =>
		(visibleTops.get(statusId) ?? []).filter((x) => x.id !== without).length;

	function place(task: TaskSummary, statusId: Id, index: number, respectFilters: boolean) {
		const column = columns.get(statusId);
		if (!column) return;
		const rest = column.filter((x) => x.id !== task.id);
		// Back where it was among what is on screen: what is not on screen does not matter.
		if (respectFilters && visibleTops.get(statusId)?.findIndex((x) => x.id === task.id) === index)
			return;
		const seen = respectFilters
			? (visibleTops.get(statusId) ?? []).filter((x) => x.id !== task.id)
			: rest;
		const plan = planMove(rest, seen, index);
		if (isSamePlace(task, statusId, column, plan.beforeId)) return;
		void mover.move(task.id, statusId, plan.beforeId, plan.position);
	}

	const changeStatus = (task: TaskSummary, statusId: Id) => setStatus(mover, task, statusId);
	function tickOff(task: TaskSummary) {
		const status = tickTarget(task, statuses);
		if (!status) return;
		lists.keep.add(task.id);
		changeStatus(task, status.id);
	}

	function describe(e: 'pickup' | 'move' | 'refused' | 'drop' | 'cancel', mv: Moving) {
		if (e === 'refused') return void (announcement = m('board.statusFollows'));
		const task = find(mv.id);
		if (!task) return;
		const at = {
			ref: task.ref,
			status: currentProject.status(mv.statusId)?.name ?? '',
			index: Math.min(mv.index, sizeWithout(mv.statusId, mv.id)) + 1,
			count: sizeWithout(mv.statusId, mv.id) + 1
		};
		if (mv.snap) {
			if (e === 'pickup') announcement = m('board.kbd.pickedUpSubtask', at);
			else if (e === 'move') announcement = at.status;
			else if (e === 'drop') announcement = m('board.kbd.droppedSubtask', at);
			else announcement = m('board.kbd.cancelled', at);
		} else if (e === 'pickup') announcement = m('board.kbd.pickedUp', at);
		else if (e === 'move') announcement = m('board.kbd.at', at);
		else if (e === 'drop') announcement = m('board.kbd.dropped', at);
		else announcement = m('board.kbd.cancelled', at);
	}

	const drag = createDrag({
		root: () => root,
		enabled: () => canEdit,
		locate,
		snaps: isSubtask,
		fixed(id) {
			const task = tasks.get(id);
			return !!task && followsSubtasks(task);
		},
		columns: () => statuses.map((s) => s.id),
		size: sizeWithout,
		commit(id, to) {
			const task = find(id);
			if (!task) return;
			if (task.parent_id !== null) changeStatus(task, to.statusId);
			else place(task, to.statusId, to.index, true);
		},
		onEvent(e, mv) {
			describe(e, mv);
			if (e === 'drop' && mv.mode === 'pointer' && mv.refused)
				toast.info(t('error.status_from_subtasks'));
			if (mv.mode !== 'keyboard') return;
			// Keep the picked-up card in view, and the focus on it when it lands in another column.
			void tick().then(() => {
				if (e === 'move')
					root
						?.querySelector('[data-slot]')
						?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
				else if (e === 'drop') focusCard(mv.id);
			});
		}
	});
	$effect(() => drag.mount());

	const movingTask = $derived(drag.moving ? find(drag.moving.id) : null);
	/** What the columns show of the move. */
	const movingCard = $derived.by((): MovingCard | null => {
		const mv = drag.moving;
		if (!mv || !movingTask) return null;
		const { statusId } = mv;
		if (!mv.snap) return { task: movingTask, statusId, index: mv.index };
		// A subtask's place in a column is given: put it there and see where it stands.
		const there = new Map(mover.overrides).set(mv.id, {
			status_id: statusId,
			position: movingTask.position
		});
		const list = withSubtasks(columns, groupSubtasks(statuses, all, there)).get(statusId);
		return {
			task: movingTask,
			statusId,
			index: (list ?? [])
				.filter((x) => x.id === mv.id || passes(x))
				.findIndex((x) => x.id === mv.id),
			slot: mv.mode === 'keyboard' || mv.landing || statusId === mv.origin.statusId
		};
	});
	// The card vanished while it was being moved (deleted by someone, filtered away): let go.
	$effect(() => {
		const id = drag.moving?.id;
		if (id !== undefined && !locate(id)) untrack(() => drag.abort());
	});

	// ── glide instead of jump (FLIP) ────────────────────────────────────────
	const layout = $derived.by(() => {
		let s: string = view;
		const rows = (x: TaskSummary) =>
			view !== 'card' || !subtasks.has(x.id)
				? x.id
				: `${x.id}.${subtasks.get(x.id)!.length}${lists.expanded.has(x.id) ? '+' : ''}`;
		for (const [id, list] of visible) s += `|${id}:` + list.map(rows).join(',');
		const mv = movingCard;
		return mv ? `${s}#${mv.task.id}@${mv.statusId}:${mv.index}${mv.slot === false ? '-' : ''}` : s;
	});
	let before: Rects | null = null;
	/** Where the focus is on a card, and whether it shows: a card that changes its column is built anew. */
	let held: { card: string; row?: string; shown: boolean } | null = null;
	$effect.pre(() => {
		void layout;
		before = root ? measure(root) : null;
		const el = document.activeElement;
		const card = el && root?.contains(el) && el.closest<HTMLElement>('[data-card-id]');
		held = card
			? {
					card: card.dataset.cardId!,
					row: el.closest<HTMLElement>('[data-row]')?.dataset.row,
					shown: el.matches(':focus-visible')
				}
			: null;
	});
	$effect(() => {
		void layout;
		if (root && before) play(root, before);
		before = null;
		// Ticking a subtask off can take its task, with the list on it, to another column.
		if (held && document.activeElement === document.body) {
			const card = root?.querySelector<HTMLElement>(`[data-card-id="${held.card}"]`);
			const row =
				held.row && card?.querySelector<HTMLElement>(`[data-row="${held.row}"] [data-stop]`);
			(row || card?.querySelector<HTMLElement>('a'))?.focus({ preventScroll: true });
			if (held.shown) card?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		}
		held = null;
	});

	// ── opening, focus and keys ─────────────────────────────────────────────
	let roving = $state<Id | null>(null);
	const tabStop = $derived.by(() => {
		let first: Id | null = null;
		for (const list of visible.values()) {
			for (const x of list) {
				if (x.id === roving) return roving;
				first ??= x.id;
			}
		}
		return first;
	});
	let menuFor = $state<Id | null>(null);
	let subtaskMenu = $state<Id | null>(null);
	let addingIn = $state<Id | null>(null);
	let addingTo = $state.raw<TaskSummary | null>(null);
	let pending = $state<PendingCard[]>([]);
	let pendingKey = 0;

	// ── the family of a card: its task and all of that one's subtasks ───────
	let pointed = $state<Id | null>(null);
	let focusedFamily = $state<Id | null>(null);
	const family = $derived.by(() => {
		if (!own) return null;
		if (movingTask) return movingTask.parent_id ?? movingTask.id;
		return pointed ?? focusedFamily;
	});

	function cardLink(id: Id): HTMLElement | null {
		return root?.querySelector<HTMLElement>(`[data-card-id="${id}"] a`) ?? null;
	}
	function focusCard(id: Id) {
		const el = cardLink(id);
		if (!el) return;
		roving = id;
		el.focus({ preventScroll: true });
		el.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	}

	function open(task: TaskSummary, e?: MouseEvent) {
		if (e) {
			// Let the browser do what the user asked for: a new tab, a new window.
			if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
			e.preventDefault();
		}
		if (menuFor !== null) {
			openedFromMenu = true;
			menuFor = null;
		}
		void taskPanel.open(task.ref);
	}

	function neighbour(task: TaskSummary, key: string): Id | null {
		const at = whereIs(task.id);
		if (!at) return null;
		const list = visible.get(at.statusId) ?? [];
		switch (key) {
			case 'ArrowUp':
				return list[at.index - 1]?.id ?? null;
			case 'ArrowDown':
				return list[at.index + 1]?.id ?? null;
			case 'Home':
				return list[0]?.id ?? null;
			case 'End':
				return list[list.length - 1]?.id ?? null;
		}
		const ids = statuses.map((s) => s.id);
		const step = key === 'ArrowLeft' ? -1 : 1;
		for (let i = ids.indexOf(at.statusId) + step; i >= 0 && i < ids.length; i += step) {
			const other = visible.get(ids[i]) ?? [];
			if (other.length > 0) return other[Math.min(at.index, other.length - 1)].id;
		}
		return null;
	}

	function pickUp(task: TaskSummary) {
		menuFor = null;
		const el = cardLink(task.id);
		if (!el) return;
		el.focus({ preventScroll: true });
		drag.pickUp(task.id, el.closest<HTMLElement>('[data-card-id]'));
	}

	function keydown(e: KeyboardEvent, task: TaskSummary) {
		if (drag.onkeydown(e)) return;
		if (drag.moving || e.ctrlKey || e.metaKey || e.altKey) return;
		switch (e.key) {
			case 'ArrowUp':
			case 'ArrowDown':
			case 'ArrowLeft':
			case 'ArrowRight':
			case 'Home':
			case 'End': {
				e.preventDefault();
				const next = neighbour(task, e.key);
				if (next !== null) focusCard(next);
				return;
			}
			case ' ':
				e.preventDefault();
				if (canEdit) pickUp(task);
				return;
			case 'm':
			case 'M':
				if (!canEdit) return;
				e.preventDefault();
				menuFor = task.id;
				return;
			case 'n':
			case 'N':
				if (!canEdit) return;
				e.preventDefault();
				addTo(task.status_id);
				return;
		}
	}

	// The move menu gives the focus back to its button, which is gone by then (and the card may
	// stand in another column): put it on the card, unless the menu opened the task.
	let hadMenu: Id | null = null;
	let openedFromMenu = false;
	$effect(() => {
		const now = menuFor;
		const was = hadMenu;
		hadMenu = now;
		if (was === null || now !== null) return;
		void tick().then(() =>
			requestAnimationFrame(() => {
				if (!openedFromMenu && !drag.moving && !taskPanel.ref) focusCard(was);
				openedFromMenu = false;
			})
		);
	});

	/**
	 * One opening of a quick-add: the first task goes to the top of the column, each further one
	 * below the one before it, so they stand in the order they were typed.
	 */
	let run = $state<{ last: Id | null }>({ last: null });
	let sending: Promise<unknown> = Promise.resolve();
	$effect(() => {
		void addingIn;
		void addingTo;
		untrack(() => (run = { last: null }));
	});

	function addTo(statusId: Id | null, parent: TaskSummary | null = null) {
		addingIn = statusId;
		addingTo = parent;
	}
	function addSubtask(task: TaskSummary) {
		const parent = task.parent_id === null ? task : tasks.get(task.parent_id);
		if (!parent) return;
		openedFromMenu = true; // the focus goes into the field, not back to the card
		menuFor = null;
		// Once the menu is gone, or it would take the focus out of the field again.
		void tick().then(() =>
			requestAnimationFrame(() => addTo(newSubtaskStatus(parent, statuses) ?? null, parent))
		);
	}

	function send(statusId: Id, title: string, after: Id | null, parentId: Id | null) {
		// A subtask goes to the end of its task's list.
		if (parentId !== null)
			return api.tasks.create(projectId, { title, status_id: statusId, parent_id: parentId });
		const column = columns.get(statusId) ?? [];
		const next = column[column.findIndex((x) => x.id === after) + 1];
		return createBefore(projectId, { title, status_id: statusId }, next?.id ?? null);
	}

	async function create(statusId: Id, title: string): Promise<boolean> {
		const key = ++pendingKey;
		const mine = run;
		const parentId = addingTo?.id ?? null;
		pending.push({ key, statusId, title, parentId, run: mine });
		// One after another: each needs to know the one before it.
		const before = sending;
		const sent = before.then(async () => {
			const task = await send(statusId, title, mine.last, parentId);
			if (filtering) pinned.add(task.id);
			tasks.setDetail(task);
			mine.last = task.id;
			return task;
		});
		sending = sent.catch(() => {});
		try {
			await sent;
			return true;
		} catch (e) {
			toast.error(m('board.add.failed'), { description: errorMessage(e) });
			return false;
		} finally {
			pending = pending.filter((p) => p.key !== key);
		}
	}

	setBoard({
		drag,
		get canEdit() {
			return canEdit;
		},
		get statuses() {
			return statuses;
		},
		get tabStop() {
			return tabStop;
		},
		get menuFor() {
			return menuFor;
		},
		set menuFor(id) {
			menuFor = id;
		},
		get addingIn() {
			return addingIn;
		},
		set addingIn(id) {
			addTo(id);
		},
		get addingTo() {
			return addingTo;
		},
		get pending() {
			return pending;
		},
		get filtering() {
			return filtering;
		},
		get view() {
			return view;
		},
		subtasksOf: (id) => subtasks.get(id) ?? NONE,
		parentOf,
		matchesText: (task) => needle !== '' && hasText(task, needle),
		accent: (id) => accents.get(id) ?? 'var(--line-strong)',
		get family() {
			return family;
		},
		pointAt: (id) => (pointed = id),
		focusIn: (id) => (focusedFamily = id),
		lists,
		get subtaskMenu() {
			return subtaskMenu;
		},
		set subtaskMenu(id) {
			subtaskMenu = id;
		},
		tick: tickOff,
		setStatus: (task: TaskSummary, status: Status) => changeStatus(task, status.id),
		open,
		focused: (task) => (roving = task.id),
		keydown,
		moveTo(task, statusId, where) {
			// The card may be rebuilt in another column: its menu must not come back with it.
			menuFor = null;
			if (task.parent_id !== null) return changeStatus(task, statusId);
			const size = (columns.get(statusId) ?? []).filter((x) => x.id !== task.id).length;
			place(task, statusId, where === 'top' ? 0 : size, false);
		},
		pickUp,
		addSubtask,
		create,
		focusCard
	});

	const count = $derived.by(() => {
		if (!loaded || topLevelCount === 0) return null;
		if (filtering) return m('board.countOf', { shown: visibleCount, count: cardCount });
		return own
			? m('board.countCards', { count: cardCount })
			: m('board.count', { count: topLevelCount });
	});

	// Dependencies changed somewhere: what the "waiting" tooltips know may be stale.
	onLive('task.detail_changed', (e) => forgetBlockers(e.task_id));
	onLive('task.updated', () => forgetBlockers());
	onLive('task.deleted', () => forgetBlockers());
</script>

<div class="flex h-full min-h-0 flex-col">
	<PageHeader title={t('nav.board')} {count} class="shrink-0">
		{#snippet actions()}
			{#if loaded && subtaskCount > 0}
				<span class="text-xs text-subtle" aria-hidden="true">{m('board.view.label')}</span>
				<SegmentedControl
					label={m('board.view.label')}
					value={view}
					options={SUBTASK_VIEWS.map((v) => ({ value: v, label: m(`board.view.${v}`) }))}
					onchange={setView}
				/>
			{/if}
		{/snippet}
		<BoardFilters
			{filters}
			users={currentProject.users}
			labels={currentProject.labels}
			showNobody={hasUnassigned || filters.assignees.includes('none')}
			meId={session.user?.id ?? null}
			onchange={setFilters}
			onclear={() => setFilters({ ...NO_FILTERS })}
			bind:input={filterInput}
		/>
	</PageHeader>

	{#if loadError && !loaded}
		<ErrorState error={loadError} onretry={load} />
	{:else if !loaded}
		<div
			class="flex min-h-0 flex-1 gap-3 overflow-hidden px-4 pb-4 sm:px-6 lg:px-8"
			aria-busy="true"
			aria-label={t('common.loading')}
		>
			{#each [3, 2, 4, 1, 2] as n, i (i)}
				<div class="flex w-[18.5rem] shrink-0 flex-col gap-2 self-start rounded-2xl bg-sunken p-2">
					<div class="flex h-9 items-center gap-2 px-1.5">
						<Skeleton class="size-3.5" circle />
						<Skeleton class="h-3.5 w-24" />
					</div>
					{#each { length: n } as _, j (j)}
						<div class="flex flex-col gap-2 rounded-xl border border-line bg-surface p-3">
							<Skeleton class="h-3 w-14" />
							<Skeleton class="h-4 {j % 2 ? 'w-3/4' : 'w-full'}" />
							{#if (i + j) % 2 === 0}<Skeleton class="h-3 w-1/2" />{/if}
						</div>
					{/each}
				</div>
			{/each}
		</div>
	{:else}
		{#if topLevelCount === 0 && pending.length === 0 && addingIn === null}
			<EmptyState
				size="sm"
				class="shrink-0 !pt-2"
				title={m('board.empty.title')}
				description={canEdit ? m('board.empty.body') : m('board.empty.viewer')}
			>
				{#if canEdit}
					<AskButton
						size="md"
						variant="secondary"
						label={assistantMessages('ask.plan')}
						question={assistantMessages('ask.planPrompt')}
					/>
				{/if}
				{#if canEdit && statuses.length > 0}
					<Button variant="primary" icon={Plus} onclick={() => addTo(statuses[0].id)}>
						{m('board.empty.action')}
					</Button>
				{/if}
			</EmptyState>
		{:else if filtering && visibleCount === 0}
			<div
				class="mx-4 mb-3 flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 rounded-xl bg-accent-soft px-4 py-2.5 text-sm text-accent-text sm:mx-6 lg:mx-8"
				role="status"
			>
				{m('board.noMatch')}
				<Button variant="ghost" size="sm" onclick={() => setFilters({ ...NO_FILTERS })}>
					{m('board.filter.clear')}
				</Button>
			</div>
		{/if}

		<div
			bind:this={root}
			data-board
			role="group"
			aria-label={m('board.columns')}
			class="bee-board flex min-h-0 flex-1 items-start gap-3 overflow-x-auto overflow-y-hidden overscroll-x-contain px-4 pb-4 sm:px-6 lg:px-8 {drag
				.moving?.mode === 'pointer'
				? ''
				: 'phone:snap-x phone:snap-mandatory phone:scroll-px-4'}"
		>
			{#each statuses as status (status.id)}
				<BoardColumn
					{status}
					cards={visible.get(status.id) ?? []}
					total={cards.get(status.id)?.length ?? 0}
					moved={movingCard}
				/>
			{/each}
			<!-- Keeps the last column off the edge when scrolled all the way. -->
			<div class="w-px shrink-0 self-stretch" aria-hidden="true"></div>
		</div>
	{/if}

	<p id="bee-board-kbd-help" class="sr-only">{canEdit ? m('board.kbd.help') : ''}</p>
	<p id="bee-board-rows-help" class="sr-only">{canEdit ? m('board.rows.help') : ''}</p>
	<div class="sr-only" aria-live="assertive" aria-atomic="true">{announcement}</div>
	{#if drag.moving && (drag.moving.mode === 'keyboard' || drag.moving.snap || drag.moving.refused)}
		<div
			class="pointer-events-none fixed inset-x-0 bottom-5 z-40 flex justify-center px-4 pb-safe"
			aria-hidden="true"
		>
			<span
				class="animate-pop-in rounded-full bg-[oklch(0.25_0.02_60)] px-3.5 py-1.5 text-xs font-medium text-[oklch(0.97_0.01_85)] shadow-lg dark:bg-[oklch(0.32_0.012_70)]"
			>
				{#if drag.moving.refused}
					{m('board.statusFollows')}
				{:else if !drag.moving.snap}
					{m('board.kbd.moving')}
				{:else}
					{m(drag.moving.mode === 'keyboard' ? 'board.kbd.movingSubtask' : 'board.drop.hint')}
				{/if}
			</span>
		</div>
	{/if}
</div>

<style>
	/* The copy of a card that follows the pointer lives on <body>, outside this component. */
	:global(.bee-drag-ghost > *) {
		transition:
			transform 180ms cubic-bezier(0.16, 1, 0.3, 1),
			box-shadow 180ms cubic-bezier(0.16, 1, 0.3, 1);
		transform-origin: 50% 40%;
	}
	:global(.bee-drag-ghost > .bee-drag-lifted) {
		transform: rotate(2.2deg) scale(1.03);
		box-shadow: var(--shadow-lg);
		border-color: var(--line-strong);
	}
	:global(.bee-board-dragging),
	:global(.bee-board-dragging *) {
		cursor: grabbing !important;
		user-select: none !important;
		-webkit-user-select: none !important;
	}
	/* Quiet scrollbars inside the columns. */
	:global(.bee-column-body) {
		scrollbar-width: thin;
		scrollbar-color: color-mix(in oklch, var(--line-strong) 80%, transparent) transparent;
	}
</style>
