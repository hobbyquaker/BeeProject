<script lang="ts">
	/**
	 * The board on the phone: one column fills the screen, swipe or tap a name for the next. Lying on its
	 * side it shows two or three, each under its name, and is swiped by column, too. A card
	 * moves through a sheet that asks where to; dragging across columns is for larger screens.
	 * Columns, placing and rollback are the board's (task 12), and so is the choice where subtasks
	 * show: as cards of their own instead of their task's card, on that card, or not at all.
	 * With `all` it is the board over all projects, as on the desktop (`board/merged.ts`).
	 */
	import {
		ArrowDownToLine,
		ArrowUpToLine,
		Check,
		CornerLeftUp,
		FolderInput,
		GitFork,
		ListChecks,
		ListPlus
	} from '@lucide/svelte';
	import { onMount, tick, untrack } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { api, type Id, type Status, type TaskSummary } from '$lib/api';
	import {
		Button,
		Dialog,
		EmptyState,
		ErrorState,
		ProjectMark,
		Skeleton,
		StatusDot,
		toast
	} from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { settleStatus } from '$lib/features/contractors/taskdone';
	import CardFace from '$lib/features/board/CardFace.svelte';
	import { changeStatus } from '$lib/features/board/actions';
	import { reducedMotion } from '$lib/features/board/flip';
	import { m } from '$lib/features/board/messages';
	import {
		buildColumns,
		familyColors,
		groupSubtasks,
		isSamePlace,
		planMove,
		withSubtasks
	} from '$lib/features/board/model';
	import {
		columnOf,
		DONE_SHOWN,
		landing,
		mergeCards,
		mergeStatuses
	} from '$lib/features/board/merged';
	import { createMover } from '$lib/features/board/moves.svelte';
	import { readView, saveView, SUBTASK_VIEWS, type SubtaskView } from '$lib/features/board/view';
	import { graphHref } from '$lib/features/graph/links';
	import { followsSubtasks, newSubtaskStatus, tickTarget } from '$lib/features/task/status';
	import { titleOf } from '$lib/features/task/title';
	import { t as core } from '$lib/i18n/index.svelte';
	import { newTaskProject, projectFilter } from '$lib/features/all/filter.svelte';
	import NoProject from '$lib/features/all/NoProject.svelte';
	import ProjectFilter from '$lib/features/all/ProjectFilter.svelte';
	import { allProjects, canEditIn, projectOf, statusOf } from '$lib/stores/allProjects.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { columnOnScreen, columnsIn } from './board.svelte';
	import { capture } from './capture.svelte';
	import { t } from './messages';
	import { frame, phone } from './phone.svelte';
	import PhoneSubtasks from './PhoneSubtasks.svelte';

	let { all: everywhere = false }: { all?: boolean } = $props();

	/** 0 stands for all projects, in what is remembered per project. */
	const projectId = $derived(everywhere ? 0 : currentProject.project!.id);
	const shownProjects = $derived(everywhere ? projectFilter.shown : [currentProject.project!]);
	/** The statuses of the projects, and the columns that are drawn: the same for a single one. */
	const realStatuses = $derived(
		everywhere ? shownProjects.flatMap((p) => p.statuses) : currentProject.statuses
	);
	const merged = $derived(everywhere ? mergeStatuses(shownProjects) : []);
	const statuses = $derived<readonly Status[]>(everywhere ? merged : realStatuses);
	const canEdit = $derived(everywhere ? newTaskProject.options.length > 0 : currentProject.canEdit);
	const canEditCard = (task: TaskSummary) => (everywhere ? canEditIn(task.project_id) : canEdit);
	const statusesOf = (task: TaskSummary): readonly Status[] =>
		everywhere ? (projectOf(task.project_id)?.statuses ?? []) : statuses;
	const columnIdOf = (statusId: Id): Id =>
		everywhere ? (columnOf(merged, statusId)?.id ?? statusId) : statusId;
	let filled = $state(false);
	const loaded = $derived(everywhere ? filled : tasks.isLoaded(projectId));

	let loadError = $state.raw<unknown>(null);
	function load() {
		loadError = null;
		const ids = everywhere ? allProjects.list.map((p) => p.id) : [projectId];
		tasks
			.loadAll(ids)
			.then(() => (filled = true))
			.catch((e) => (loadError = e));
	}
	const wanted = $derived(everywhere ? allProjects.list.map((p) => p.id).join() : `${projectId}`);
	$effect(() => {
		void wanted;
		untrack(load);
	});

	const mover = createMover({
		send: (id, data) => api.tasks.move(id, data),
		apply: (task) => tasks.set(task),
		current: (id) => tasks.get(id),
		settled(before, after) {
			void settleStatus(before, after);
			parentMoved(before, after);
		},
		onError: (e) => toast.error(t('board.moveFailed'), { description: errorMessage(e) })
	});
	const all = $derived(shownProjects.flatMap((p) => tasks.inProject(p.id)));
	const columns = $derived(buildColumns(realStatuses, all, mover.overrides));

	// ── subtasks ──
	const last: { subtasks?: ReadonlyMap<Id, readonly TaskSummary[]> } = {};
	const subtasks = $derived(
		(last.subtasks = groupSubtasks(realStatuses, all, mover.overrides, last.subtasks))
	);
	/** The desktop board's setting: this browser shows subtasks the same way in both layouts. */
	let view = $derived<SubtaskView>(readView(session.user?.id, projectId));
	const own = $derived(view === 'own');
	let choosing = $state(false);
	/** Everything that has a card, in the order of the screen. */
	const cards = $derived.by(() => {
		const byStatus = own ? withSubtasks(columns, subtasks) : columns;
		return everywhere ? mergeCards(merged, byStatus) : byStatus;
	});
	/** What all projects have finished is long: the latest first, the rest when asked for. */
	const unfolded = new SvelteSet<Id>();
	const isLong = (s: Status, length: number) =>
		everywhere && s.category === 'done' && length > DONE_SHOWN + 5 && !unfolded.has(s.id);

	const colors = $derived(own ? familyColors(subtasks) : new Map<Id, string>());
	const parentOf = (task: TaskSummary) =>
		task.parent_id === null ? undefined : tasks.get(task.parent_id);
	const lists = { expanded: new SvelteSet<Id>(), keep: new SvelteSet<Id>() };

	function setView(next: SubtaskView) {
		view = next;
		choosing = false;
		lists.keep.clear();
		saveView(session.user?.id, projectId, next);
	}
	function tickOff(task: TaskSummary) {
		const status = tickTarget(task, statusesOf(task));
		if (!status) return;
		lists.keep.add(task.id); // it must not vanish under the thumb
		changeStatus(mover, task, status.id);
	}

	// ── which column is on screen ──
	let pager = $state<HTMLElement>();
	let names = $state<HTMLElement>();
	const current = $derived(
		Math.max(
			0,
			statuses.findIndex((s) => s.id === columnOnScreen.get(projectId))
		)
	);
	/** The columns side by side: one, or on a phone lying on its side two or three. */
	let room = $state(0);
	const side = $derived(phone.lying ? columnsIn(room, statuses.length) : { count: 1, width: room });
	const first = $derived(Math.max(0, Math.min(current, statuses.length - side.count)));
	const onScreen = (index: number) => index >= first && index < first + side.count;
	/** Where the board stands to show this column; the last ones share a place. */
	const leftOf = (index: number, el: HTMLElement) =>
		Math.min(index * side.width, el.scrollWidth - el.clientWidth);
	/** Where work happens: what is running, else what can start, else the first with something in it. */
	const best = () =>
		statuses.find((s) => s.category === 'active' && cards.get(s.id)?.length) ??
		statuses.find((s) => s.category === 'ready' && cards.get(s.id)?.length) ??
		statuses.find((s) => cards.get(s.id)?.length) ??
		statuses[0];

	/**
	 * While the board travels to a column that was asked for, that column counts as the one on screen:
	 * the ones it passes do not, nor does a place where the browser drops it. Firefox snaps to the
	 * column of an earlier tap when anything else scrolls in here on the way (B-14).
	 */
	let travelling = false;
	let touching = false;
	let quiet: ReturnType<typeof setTimeout> | undefined;
	let frameId = 0;
	const behavior = () => (reducedMotion() ? 'instant' : 'smooth');

	function show(index: number, how: 'smooth' | 'instant' = behavior()) {
		const id = statuses[index]?.id;
		if (!pager || id === undefined) return;
		columnOnScreen.set(projectId, id);
		travelling = true;
		touching = false;
		pager.scrollTo({ left: leftOf(index, pager), behavior: how });
		settle();
	}
	/**
	 * Once nothing has moved for a moment: is it where it was sent, and not between two columns?
	 * (Not every browser has `scrollend`.) On a busy phone the moment can be over before the page has
	 * heard that the board glides, and Chromium adds a jump made then to the glide: it ended a column or
	 * more too far (B-29). Two frames later the page knows; a scroll in them starts the moment again.
	 */
	function settle() {
		stopWaiting();
		quiet = setTimeout(() => {
			frameId = requestAnimationFrame(() => (frameId = requestAnimationFrame(settled)));
		}, 250);
	}
	function stopWaiting() {
		clearTimeout(quiet);
		cancelAnimationFrame(frameId);
	}
	function settled() {
		if (touching) return; // when the finger is lifted
		travelling = false;
		if (!pager) return;
		const left = leftOf(current, pager);
		if (Math.abs(pager.scrollLeft - left) > 1) pager.scrollTo({ left, behavior: 'instant' });
	}
	/** A finger or a wheel takes over: from here on the board is where it is moved to. */
	function takeOver() {
		if (!travelling) return;
		travelling = false;
		onscroll();
	}
	onMount(() => stopWaiting);
	let placed = $state(false);
	$effect(() => {
		if (!loaded || !pager || !room || placed) return;
		untrack(() => {
			if (!statuses.some((s) => s.id === columnOnScreen.get(projectId)))
				columnOnScreen.set(projectId, best()?.id ?? 0);
			show(current, 'instant');
			placed = true;
		});
	});
	function onscroll() {
		if (!pager || !placed) return;
		settle();
		if (travelling) return;
		const id = statuses[Math.round(pager.scrollLeft / side.width)]?.id;
		if (id !== undefined) columnOnScreen.set(projectId, id);
	}
	$effect(() => {
		const el = names?.children[current] as HTMLElement | undefined;
		if (!el || !names) return;
		names.scrollTo({
			left: el.offsetLeft - (names.clientWidth - el.offsetWidth) / 2,
			behavior: behavior()
		});
	});
	// Turned on its side the columns have another width: stay on the same one, at once (the browser
	// scrolls on its own meanwhile) and when they have it.
	onMount(() => {
		const keep = () => show(current, 'instant');
		window.addEventListener('resize', keep);
		return () => window.removeEventListener('resize', keep);
	});
	$effect(() => {
		void side.width;
		if (untrack(() => placed)) untrack(() => show(current, 'instant'));
	});

	$effect(() => {
		if (canEdit && statuses.length)
			return frame.onFab({
				label: t('new.title'),
				run: write
			});
	});
	const before = (statusId: Id) => columns.get(statusId)?.[0]?.id ?? null;
	function write() {
		if (everywhere) {
			const column = merged[current];
			const into = newTaskProject.value;
			const statusIn = (id: Id) =>
				column && column.category !== 'done'
					? landing(projectOf(id)?.statuses ?? [], column)?.id
					: undefined;
			capture.start(into && statusIn(into.id), {
				projectId: into?.id,
				statusIn,
				before,
				created: showCard
			});
			return;
		}
		capture.start(statuses[current]?.id, {
			before,
			created: showTop
		});
	}
	/** One more subtask for the task of this card. */
	function writeSubtask(task: TaskSummary) {
		const parent = task.parent_id === null ? task : tasks.get(task.parent_id);
		moving = null;
		if (!parent) return;
		capture.start(newSubtaskStatus(parent, statusesOf(parent)), { parent, created: showCard });
	}
	/** Scrolls the column only: `scrollIntoView` would push the pager sideways, too. */
	function showCard(task: TaskSummary) {
		const columnId = columnIdOf(task.status_id);
		const column = statuses.findIndex((s) => s.id === columnId);
		if (column < 0) return;
		if (!onScreen(column)) show(column);
		void tick().then(() => {
			const column = document.getElementById(`column-${columnId}`);
			const card = column?.querySelector(`[data-card="${task.ref}"]`);
			if (!column || !card) return;
			const c = column.getBoundingClientRect();
			const top = card.getBoundingClientRect().top - c.top + column.scrollTop;
			column.scrollTo({ top: top - c.height / 3, behavior: behavior() });
		});
	}
	/** A fresh project: the bee instead of five empty columns. */
	const nothing = $derived(all.length === 0);

	/** A new task stands at the top: go there, or it looks as if nothing had happened. */
	function showTop(task: TaskSummary) {
		if (!onScreen(statuses.findIndex((s) => s.id === task.status_id))) return;
		document.getElementById(`column-${task.status_id}`)?.scrollTo({ top: 0, behavior: 'smooth' });
	}

	// ── moving a card ──
	let moving = $state.raw<TaskSummary | null>(null);
	let sheetTask = $state.raw<TaskSummary | null>(null);
	$effect(() => {
		if (moving) sheetTask = moving;
	});

	/** Whose steps the graph can show from here: the task's own, or those of its parent. */
	const ordered = $derived(
		sheetTask && (sheetTask.subtask_count > 0 ? sheetTask : parentOf(sheetTask))
	);

	function place(task: TaskSummary, statusId: Id, index: number): boolean {
		const column = columns.get(statusId);
		if (!column) return false;
		const rest = column.filter((x) => x.id !== task.id);
		const to = planMove(rest, rest, index);
		if (isSamePlace(task, statusId, column, to.beforeId)) return false;
		void mover.move(task.id, statusId, to.beforeId, to.position);
		return true;
	}
	async function moveTo(statusId: Id, where: 'top' | 'bottom') {
		const task = moving;
		moving = null;
		if (!task) return;
		if (task.parent_id !== null || everywhere) {
			const before = task.status_id;
			if (statusId === before) return;
			const end = (id: Id) =>
				task.parent_id === null ? (columns.get(id)?.at(-1)?.position ?? 0) + 1024 : undefined;
			changeStatus(mover, task, statusId, end(statusId));
			await tick();
			moved(statusId, () => {
				const now = all.find((x) => x.id === task.id);
				if (now) changeStatus(mover, now, before, end(before));
			});
			return;
		}
		const from = { status: task.status_id, index: columns.get(task.status_id)!.indexOf(task) };
		if (!place(task, statusId, where === 'top' ? 0 : Infinity) || statusId === from.status) return;
		await tick();
		moved(statusId, () => {
			const now = columns.get(statusId)?.find((x) => x.id === task.id) ?? tasks.get(task.id);
			if (now) place(now, from.status, from.index);
		});
	}
	/** The task of a list on a card went to another column with its subtask: say where it is now. */
	function parentMoved(before: TaskSummary, after: TaskSummary) {
		const parent = after.parent_id === null ? undefined : tasks.get(after.parent_id);
		if (!parent || view !== 'card' || before.status_id === after.status_id) return;
		if (onScreen(statuses.findIndex((s) => s.id === columnIdOf(parent.status_id)))) return;
		toast.info(
			t('board.parentMoved', {
				title: parent.title,
				status: statusOf(parent.status_id)?.name ?? ''
			}),
			{
				action: {
					label: core('common.undo'),
					run() {
						const now = tasks.get(after.id);
						if (now) changeStatus(mover, now, before.status_id);
					}
				}
			}
		);
	}
	function moved(statusId: Id, undo: () => void) {
		toast.success(t('board.moved', { status: statusOf(statusId)?.name ?? '' }), {
			action: { label: core('common.undo'), run: undo }
		});
	}
</script>

<svelte:head><title>{t('tab.board')} · BeeProject</title></svelte:head>

{#snippet subtaskView()}
	<button
		type="button"
		class="mr-1.5 flex size-11 shrink-0 items-center justify-center rounded-full text-muted active:bg-hover lying:mr-0 lying:size-10"
		aria-label={t('board.subtasks', { view: m(`board.view.${view}`) })}
		aria-haspopup="dialog"
		onclick={() => (choosing = true)}
	>
		<ListChecks size={21} strokeWidth={1.8} aria-hidden="true" />
	</button>
{/snippet}

{#if loadError && !loaded}
	<ErrorState error={loadError} onretry={load} />
{:else if !loaded}
	<div class="flex flex-col gap-3 px-3 pt-3" aria-busy="true">
		<Skeleton class="h-11 w-full rounded-full" />
		{#each [1, 2, 3] as n (n)}<Skeleton class="h-24 w-full rounded-2xl" />{/each}
	</div>
{:else}
	<div class="flex h-full flex-col">
		{#if everywhere && !phone.lying}<ProjectFilter class="shrink-0 px-3 pt-2.5" />{/if}
		{#if shownProjects.length === 0}<NoProject />{/if}
		{#if phone.lying}
			{#if everywhere || subtasks.size > 0}
				<!-- At the end of the line with the names of the columns. -->
				<div class="relative z-20 h-0">
					<!-- The cards begin right below. -->
					<div
						class="bee-bar absolute top-0 right-0 flex h-9 items-center bg-canvas pl-1 [--reach:0px]"
					>
						{#if everywhere}<ProjectFilter small />{/if}
						{#if subtasks.size > 0}{@render subtaskView()}{/if}
					</div>
				</div>
			{/if}
		{:else}
			<div class="shrink-0 items-center {shownProjects.length === 0 ? 'hidden' : 'flex'}">
				<div
					bind:this={names}
					class="relative flex min-w-0 flex-1 [scrollbar-width:none] gap-2 overflow-x-auto px-3 py-2.5 {subtasks.size >
					0
						? '[mask-image:linear-gradient(to_right,black_calc(100%-1.25rem),transparent)] pr-6'
						: ''}"
					role="tablist"
					aria-label={t('board.columns')}
				>
					{#each statuses as s, i (s.id)}
						{const on = $derived(i === current)}
						<button
							type="button"
							role="tab"
							id="column-tab-{s.id}"
							aria-selected={on}
							aria-controls="column-{s.id}"
							class="inline-flex h-11 shrink-0 items-center gap-2 rounded-full border px-4 text-sm font-medium transition-colors {on
								? 'border-line-strong bg-surface text-fg shadow-sm'
								: 'border-transparent bg-sunken text-muted'}"
							onclick={() => show(i)}
						>
							<StatusDot category={s.category} color={s.color} label="" />
							{s.name}
							<span class="text-subtle tabular">{cards.get(s.id)?.length ?? 0}</span>
						</button>
					{/each}
				</div>
				{#if subtasks.size > 0}{@render subtaskView()}{/if}
			</div>
		{/if}

		<div
			bind:this={pager}
			bind:clientWidth={room}
			role="presentation"
			class="flex min-h-0 flex-1 snap-x snap-mandatory [scrollbar-width:none] overflow-x-auto overflow-y-hidden overscroll-x-contain"
			{onscroll}
			onwheel={takeOver}
			ontouchstart={() => (touching = true)}
			ontouchmove={takeOver}
			ontouchend={(e) => {
				touching = e.touches.length > 0;
				settle();
			}}
			ontouchcancel={() => {
				touching = false;
				takeOver(); // the browser has made a swipe of it
			}}
		>
			{#each statuses as s, i (s.id)}
				{const whole = $derived(cards.get(s.id) ?? [])}
				{const column = $derived(isLong(s, whole.length) ? whole.slice(0, DONE_SHOWN) : whole)}
				<div
					id="column-{s.id}"
					role={phone.lying ? 'region' : 'tabpanel'}
					aria-labelledby="column-tab-{s.id}"
					inert={!phone.lying && i !== current}
					style:width={phone.lying ? `${side.width}px` : null}
					class="h-full w-full shrink-0 snap-start snap-always overflow-y-auto overscroll-y-contain px-3 pt-0.5 pb-28 lying:px-1.5 lying:pt-0 lying:pb-[calc(4.25rem+var(--safe-bottom))]"
				>
					{#if phone.lying}
						<h2
							id="column-tab-{s.id}"
							class="sticky top-0 z-10 -mx-1.5 flex h-9 items-center gap-2 bg-canvas px-3 text-sm font-semibold text-fg {i !==
							first + side.count - 1
								? ''
								: everywhere
									? 'pr-24'
									: subtasks.size > 0
										? 'pr-9'
										: ''}"
						>
							<StatusDot category={s.category} color={s.color} label="" />
							<span class="truncate">{s.name}</span>
							<span class="font-medium text-subtle tabular">{cards.get(s.id)?.length ?? 0}</span>
						</h2>
					{/if}
					{#if column.length === 0 && nothing}
						<EmptyState
							title={m('board.empty.title')}
							description={canEdit ? m('board.empty.body') : m('board.empty.viewer')}
						>
							{#if canEdit}
								<Button variant="primary" size="lg" onclick={write}>
									{m('board.empty.action')}
								</Button>
								{#if !everywhere}
									<AskButton
										size="lg"
										variant="secondary"
										label={assistantMessages('ask.plan')}
										question={assistantMessages('ask.planPrompt')}
									/>
								{/if}
							{/if}
						</EmptyState>
					{:else if column.length === 0}
						<p class="py-16 text-center text-sm text-subtle">{t('board.empty')}</p>
					{:else}
						<ul class="flex flex-col gap-2.5">
							{#each column as task (task.id)}
								{const small = $derived(task.parent_id !== null)}
								{const color = $derived(small ? colors.get(task.parent_id!) : undefined)}
								{const project = $derived(everywhere ? projectOf(task.project_id) : undefined)}
								{const editable = $derived(canEditCard(task))}
								<li
									data-card={task.ref}
									class="relative overflow-clip rounded-2xl border border-line bg-surface shadow-xs {small
										? '-mt-1'
										: ''}"
								>
									{#if project}
										<ProjectMark {project} as="tab" />
									{:else if color}
										<!-- The colour the subtasks of one task share. -->
										<span
											class="absolute inset-y-0 left-0 w-[3px]"
											style="background: {color}"
											aria-hidden="true"
										></span>
									{/if}
									<div class="relative flex">
										<div
											class="min-w-0 flex-1 pl-4 lying:pl-3 [&_p]:leading-snug {small
												? 'py-2.5 [&_p]:text-[0.9375rem]'
												: 'py-3 [&_p]:text-base'}"
										>
											<a
												href={taskPanel.href(task.ref)}
												aria-label="{task.ref} {titleOf(task)}{project ? `, ${project.name}` : ''}"
												class="absolute inset-0 rounded-2xl [-webkit-touch-callout:none]"
											></a>
											<div class="pointer-events-none relative">
												<CardFace {task} parent={parentOf(task)} tips={false} />
											</div>
										</div>
										{#if editable}
											<button
												type="button"
												class="relative flex w-14 shrink-0 items-center justify-center rounded-r-2xl text-muted active:bg-hover lying:w-11"
												aria-label={t('board.move', { title: titleOf(task) })}
												aria-haspopup="dialog"
												onclick={() => (moving = task)}
											>
												<FolderInput size={21} strokeWidth={1.8} aria-hidden="true" />
											</button>
										{:else}
											<span class="w-4"></span>
										{/if}
									</div>
									{#if view === 'card' && subtasks.has(task.id)}
										<PhoneSubtasks
											{task}
											subtasks={subtasks.get(task.id)!}
											canEdit={editable}
											{lists}
											ontick={tickOff}
											onstatus={(sub, status) => changeStatus(mover, sub, status.id)}
										/>
									{/if}
								</li>
							{/each}
						</ul>
						{#if column.length < whole.length}
							<Button variant="ghost" block class="mt-2" onclick={() => unfolded.add(s.id)}>
								{m('board.column.more', { count: whole.length - column.length })}
							</Button>
						{/if}
					{/if}
				</div>
			{/each}
		</div>
	</div>
{/if}

<Dialog
	open={moving !== null}
	title={t('board.moveTitle')}
	description={sheetTask ? titleOf(sheetTask) : undefined}
	onclose={() => (moving = null)}
>
	{#if sheetTask && followsSubtasks(sheetTask)}
		{const status = $derived(statusOf(sheetTask.status_id))}
		<p class="flex items-center gap-3.5 rounded-xl bg-sunken px-3 py-3 text-base text-fg">
			<StatusDot category={sheetTask.status_category} color={status?.color} size={19} label="" />
			<span class="min-w-0">
				<span class="block truncate font-medium">{status?.name}</span>
				<span class="block text-[0.8125rem] text-muted">{core('status.follows')}</span>
			</span>
		</p>
	{:else}
		<ul class="-mx-2 flex flex-col gap-0.5">
			{#each sheetTask ? statusesOf(sheetTask) : [] as s (s.id)}
				{const here = $derived(s.id === sheetTask?.status_id)}
				<li>
					<button
						type="button"
						disabled={here}
						class="flex min-h-13 w-full items-center gap-3.5 rounded-xl px-3 text-left text-base transition-colors active:bg-hover {here
							? 'bg-sunken text-muted'
							: 'text-fg'}"
						onclick={() => void moveTo(s.id, 'bottom')}
					>
						<StatusDot category={s.category} color={s.color} size={19} label="" />
						<span class="min-w-0 flex-1 truncate font-medium">{s.name}</span>
						{#if here}
							<span class="text-[0.8125rem]">{t('board.here')}</span>
							<Check size={18} aria-hidden="true" />
						{/if}
					</button>
				</li>
			{/each}
		</ul>
	{/if}
	{#if sheetTask && parentOf(sheetTask)}
		{const parent = $derived(parentOf(sheetTask)!)}
		<!-- A subtask has its place in its task's list, so there is no top and bottom here. -->
		<div class="mt-3 border-t border-line pt-4">
			<Button
				block
				icon={CornerLeftUp}
				onclick={() => {
					moving = null;
					void taskPanel.open(parent.ref);
				}}
			>
				<span class="truncate">{t('board.toParent', { title: parent.title })}</span>
			</Button>
		</div>
	{:else if !everywhere}
		<div class="mt-3 grid grid-cols-2 gap-2 border-t border-line pt-4">
			<Button
				icon={ArrowUpToLine}
				onclick={() => sheetTask && void moveTo(sheetTask.status_id, 'top')}
			>
				{t('board.top')}
			</Button>
			<Button
				icon={ArrowDownToLine}
				onclick={() => sheetTask && void moveTo(sheetTask.status_id, 'bottom')}
			>
				{t('board.bottom')}
			</Button>
		</div>
	{/if}
	{#if sheetTask && own}
		{const task = $derived(sheetTask)}
		<Button block icon={ListPlus} onclick={() => writeSubtask(task)} class="mt-2">
			{m(task.parent_id === null ? 'board.menu.addSubtask' : 'board.menu.addSibling')}
		</Button>
	{/if}
	{#if ordered}
		<Button block variant="ghost" icon={GitFork} href={graphHref(ordered.ref)} class="mt-2">
			{m('board.menu.graph')}
		</Button>
	{/if}
</Dialog>

<Dialog bind:open={choosing} title={t('board.subtasksTitle')}>
	<div class="-mx-2 flex flex-col gap-0.5" role="radiogroup" aria-label={t('board.subtasksTitle')}>
		{#each SUBTASK_VIEWS as v (v)}
			<button
				type="button"
				role="radio"
				aria-checked={v === view}
				class="flex min-h-15 w-full items-center gap-3.5 rounded-xl px-3 py-2.5 text-left transition-colors active:bg-hover {v ===
				view
					? 'bg-sunken'
					: ''}"
				onclick={() => setView(v)}
			>
				<span class="min-w-0 flex-1">
					<span class="block text-base font-medium text-fg">{m(`board.view.${v}`)}</span>
					<span class="block text-sm text-muted">{t(`board.view.${v}`)}</span>
				</span>
				{#if v === view}<Check size={18} class="text-accent-text" aria-hidden="true" />{/if}
			</button>
		{/each}
	</div>
</Dialog>
