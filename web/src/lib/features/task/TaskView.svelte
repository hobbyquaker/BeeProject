<script lang="ts">
	/**
	 * One task: header, properties and everything that hangs on it. Sections without content take
	 * no space; what can be added stands in one quiet row instead.
	 * Rendered by TaskPanel, once per ref.
	 */
	import {
		Ban,
		Check,
		Ellipsis,
		GitFork,
		HardHat,
		Link,
		ListTree,
		Maximize2,
		MessageSquare,
		Paperclip,
		Scale,
		ShoppingCart,
		SquareKanban,
		SquareArrowOutUpRight,
		Trash2,
		X
	} from '@lucide/svelte';
	import { onMount, tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { isAllProjects } from '$lib/components/shell/nav';
	import { api, isApiError, isRestricted, type Id, type TaskSummary } from '$lib/api';
	import {
		Button,
		Dialog,
		EmptyState,
		ErrorState,
		IconButton,
		type IconComponent,
		Menu,
		MenuItem,
		MenuSeparator,
		Skeleton,
		StatusDot,
		TaskRef,
		toast,
		Tooltip
	} from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import * as Commissions from '$lib/features/contractors/TaskCommissions.svelte';
	import { draftOf } from '$lib/features/decisions/drafts';
	import * as Decisions from '$lib/features/decisions/TaskDecisions.svelte';
	import * as Shopping from '$lib/features/shopping/TaskShoppingList.svelte';
	import { TaskWatch } from '$lib/features/watch';
	import { formatMoney, t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { sectionIn, taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { parseTaskRef } from '$lib/utils/project';
	import { stayAt } from '$lib/utils/stayAt';
	import { assign, isAssigned, withAssignee } from '$lib/utils/assignees';
	import Attachments from './Attachments.svelte';
	import Dependencies from './Dependencies.svelte';
	import Description from './Description.svelte';
	import NeedNote from './NeedNote.svelte';
	import { sweepDrafts } from './drafts';
	import { t } from './messages';
	import { Panel, providePanel, type PanelMode, type SectionId } from './panel.svelte';
	import Properties from './Properties.svelte';
	import Section from './Section.svelte';
	import { runShortcut } from './shortcuts';
	import { followsSubtasks } from './status';
	import Subtasks from './Subtasks.svelte';
	import TaskPicker from './TaskPicker.svelte';
	import Timeline from './Timeline.svelte';
	import TaskTitle from './TaskTitle.svelte';
	import { titleOf } from './title';
	import TitleField from './TitleField.svelte';
	import { Uploads } from './uploads.svelte';

	let { ref, mode }: { ref: string; mode: PanelMode } = $props();

	// A new ref is a new TaskView (keyed in TaskPanel).
	const panel = providePanel(untrack(() => new Panel(ref, mode)));
	const detail = panel.detail;
	const uploads = new Uploads(detail);
	onMount(() => {
		sweepDrafts();
		return detail.connect();
	});

	const task = $derived(detail.task);
	const summary = $derived(detail.summary);
	/** The sections read the open project (statuses, members, currency): it must be the task's. */
	const ready = $derived(task !== null && currentProject.id === task.project_id);
	const taskId = $derived(task?.id);
	const parent = $derived(task?.parent_id ? (tasks.get(task.parent_id) ?? task.parent) : null);
	const done = $derived(summary?.status_category === 'done');

	// A task of another project takes its project along (a link in a text, a dependency).
	$effect(() => {
		if (isAllProjects(page.url.pathname)) return; // they load the task's project themselves
		if (mode === 'drawer' && task && currentProject.id && currentProject.id !== task.project_id)
			void goto(panel.href(task.ref), { replace: true, reset: false });
	});

	let root = $state<HTMLElement>();
	let scroller = $state<HTMLElement>();
	let picker = $state<HTMLInputElement>();
	let adopting = $state(false);

	// ── sections ──
	const has = $derived<Record<SectionId, boolean>>({
		decisions: detail.counts.decisions > 0,
		subtasks: detail.subtasks.length > 0,
		shopping: detail.counts.shopping > 0,
		commissions: detail.counts.commissions > 0,
		dependencies:
			detail.blockedBy.length +
				detail.blocks.length +
				detail.options.length +
				detail.decisions.length >
			0,
		files: (task?.attachments.length ?? 0) + uploads.list.length > 0
	});
	const shows = (id: SectionId) => has[id] || (panel.wanted.has(id) && panel.canEdit);

	/** The features that build these sections replace the placeholders, which say so themselves. */
	const built = (module: object) => !('placeholder' in module);
	const addable = $derived(
		(
			[
				{ id: 'subtasks', icon: ListTree, label: t('subtasks.title'), on: !task?.parent_id },
				{ id: 'shopping', icon: ShoppingCart, label: t('shopping.add'), on: built(Shopping) },
				{ id: 'decisions', icon: Scale, label: t('decisions.add'), on: built(Decisions) },
				{ id: 'commissions', icon: HardHat, label: t('commissions.add'), on: built(Commissions) },
				{ id: 'dependencies', icon: GitFork, label: t('deps.add'), on: true },
				{ id: 'files', icon: Paperclip, label: t('files.add'), on: true }
			] satisfies { id: SectionId; icon: IconComponent; label: string; on: boolean }[]
		).filter((s) => s.on && !shows(s.id))
	);

	async function want(id: SectionId) {
		if (id === 'files') return picker?.click();
		panel.wanted.add(id);
		panel.fold(id, false);
		await tick();
		const section = root?.querySelector<HTMLElement>(`[data-section="${id}"]`);
		section?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
		// The other features load first; their field appears a moment later.
		for (let i = 0; i < 20 && section?.isConnected; i++) {
			const field = section.querySelector<HTMLElement>(
				'input:not([type="hidden"], [type="file"]), textarea, div button:not([aria-expanded="true"])'
			);
			if (field) {
				field.focus({ preventScroll: true });
				// An empty list starts with its "add" button: that is what was asked for.
				if (field instanceof HTMLButtonElement) field.click();
				return;
			}
			await new Promise((r) => setTimeout(r, 50));
		}
	}

	// A decision somebody was writing down shows itself, also when it would be the first one.
	$effect(() => {
		if (ready && panel.canEdit && taskId !== undefined && draftOf(taskId))
			panel.wanted.add('decisions');
	});

	// A link to a section (`#shopping`): show it, also after the sections above it have loaded.
	$effect(() => {
		const id = sectionIn(page.url.hash);
		if (!id || !ready || !root) return;
		untrack(() => panel.fold(id, false));
		return stayAt(() => root?.querySelector(`[data-section="${id}"]`));
	});

	// ── header ──
	const link = $derived(`${location.origin}/t/${detail.ref}`);
	async function copyLink() {
		try {
			await navigator.clipboard.writeText(link);
			toast.success(t('panel.linkCopied'));
		} catch {
			// No clipboard without https: show it, so it can be copied by hand.
			toast.info(link, { duration: 0 });
		}
	}
	const boardHref = $derived(
		`/p/${parseTaskRef(detail.ref)?.key ?? ''}/board?task=${encodeURIComponent(detail.ref)}`
	);
	async function leave() {
		if (mode === 'drawer') await taskPanel.close();
		else await goto(`/p/${parseTaskRef(detail.ref)?.key ?? ''}/board`);
	}

	async function undoRemove(id: Id) {
		try {
			tasks.setDetail(await api.trash.restore(id, { undo: true }));
		} catch (e) {
			toast.error(e);
		}
	}
	async function remove() {
		if (!task) return;
		const { id, ref } = task;
		const description = titleOf(task);
		const gone = await detail.change(() => api.tasks.remove(id).then(() => true));
		if (!gone) return;
		tasks.remove(id);
		// No question before: this brings everything back, and later the trash does.
		toast.success(t('panel.wasDeleted', { ref }), {
			description,
			duration: 8000,
			action: { label: core('common.undo'), run: () => void undoRemove(id) }
		});
		await leave();
	}
	async function adopt(under: TaskSummary) {
		adopting = false;
		await detail.update({ parent_id: under.id }, { parent_id: under.id });
	}

	function assignMe() {
		const me = currentProject.users.find((u) => session.isMe(u.id));
		if (me && task && !isAssigned(task, me.id))
			void detail.update(
				...assign(withAssignee(task, me, currentProject.project?.multiple_assignees ?? true))
			);
	}

	function toComments() {
		root
			?.querySelector('[data-section="activity"]')
			?.scrollIntoView({ block: 'start', behavior: 'smooth' });
	}

	// Watching the project changes who watches this task.
	let projectWatched: boolean | undefined;
	$effect(() => {
		const now = currentProject.project?.watching;
		if (projectWatched !== undefined && now !== undefined && now !== projectWatched)
			untrack(() => detail.refresh());
		projectWatched = now;
	});

	/** Before the view behind the panel: the same letters may mean something there. */
	function onkeydown(e: KeyboardEvent) {
		if (!ready || !root || !runShortcut(e, root, panel, assignMe)) return;
		e.preventDefault();
		e.stopImmediatePropagation();
	}
	/** Links to tasks change the panel, not the page: no scrolling to the top behind it. */
	function onclick(e: MouseEvent) {
		if (e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey)
			return;
		const a = (e.target as Element).closest('a');
		if (!a || a.target || a.origin !== location.origin || !a.search.includes('task=')) return;
		e.preventDefault();
		// Before the text's own handler, which would replace the entry: "back" leads to this task.
		e.stopPropagation();
		void goto(a.pathname + a.search + a.hash, { reset: false });
	}

	// ── files dropped anywhere ──
	let depth = $state(0);
	const carriesFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files');
	/** The text fields take files themselves. */
	const overEditor = (e: DragEvent) => !!(e.target as Element).closest?.('.bee-control');
	let onEditor = $state(false);

	function upload(files: Iterable<File> | null | undefined) {
		if (task && files) uploads.add(files, task.project_id, task.id);
	}
	function ondragover(e: DragEvent) {
		if (!carriesFiles(e)) return;
		onEditor = overEditor(e);
		if (onEditor || !panel.canEdit || !ready) return;
		e.preventDefault();
		e.dataTransfer!.dropEffect = 'copy';
	}
	function ondrop(e: DragEvent) {
		depth = 0;
		if (e.defaultPrevented || overEditor(e) || !carriesFiles(e)) return;
		e.preventDefault();
		if (panel.canEdit && ready) upload(e.dataTransfer!.files);
	}

	const shoppingMeta = $derived(
		task?.shopping_open_count
			? `${t('shopping.open', { count: task.shopping_open_count })} · ${formatMoney(task.shopping_open_cents, currentProject.currency)}`
			: null
	);
</script>

<svelte:window onkeydowncapture={onkeydown} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
	bind:this={root}
	class="relative flex h-full min-h-0 flex-col"
	onclickcapture={onclick}
	ondragenter={(e) => carriesFiles(e) && depth++}
	ondragleave={(e) => carriesFiles(e) && (depth = Math.max(0, depth - 1))}
	{ondragover}
	{ondrop}
>
	<header class="shrink-0 border-b border-line px-4 pt-safe sm:px-6">
		<div class="flex h-12 items-center gap-1 {mode === 'page' ? 'mx-auto w-full max-w-6xl' : ''}">
			<div class="flex min-w-0 flex-1 items-center gap-2">
				<TaskRef ref={detail.ref} />
			</div>
			{#if task && task.comment_count > 0}
				<Button
					size="sm"
					variant="ghost"
					icon={MessageSquare}
					class="tabular"
					aria-label={t('panel.toComments')}
					onclick={toComments}
				>
					{task.comment_count}
				</Button>
			{/if}
			{#if ready && task}
				<AskButton
					label={assistantMessages('ask.task')}
					title={assistantMessages('ask.taskLong')}
					compact
				/>
				<TaskWatch
					{task}
					parentTitle={parent?.title}
					bind:open={panel.menus.watch}
					onchange={(on) => void detail.watch(on)}
				/>
			{/if}
			<div class="flex max-sm:hidden">
				<IconButton icon={Link} label={t('panel.copyLink')} onclick={copyLink} />
				{#if mode === 'drawer'}
					<IconButton icon={Maximize2} label={t('panel.fullPage')} href="/t/{detail.ref}" />
				{:else}
					<IconButton icon={SquareKanban} label={t('panel.onBoard')} href={boardHref} />
				{/if}
			</div>
			<Menu align="end">
				{#snippet trigger(props)}
					<IconButton {...props} icon={Ellipsis} label={core('common.more')} tooltip={false} />
				{/snippet}
				<MenuItem icon={Link} onselect={() => void copyLink()}>{t('panel.copyLink')}</MenuItem>
				{#if mode === 'drawer'}
					<MenuItem class="phone:hidden" icon={Maximize2} href="/t/{detail.ref}">
						{t('panel.fullPage')}
					</MenuItem>
				{:else}
					<MenuItem icon={SquareKanban} href={boardHref}>{t('panel.onBoard')}</MenuItem>
				{/if}
				{#if ready && panel.canEdit && task}
					<MenuSeparator />
					{#if task.parent_id}
						<MenuItem
							icon={SquareArrowOutUpRight}
							onselect={() => void detail.update({ parent_id: null }, { parent_id: null })}
						>
							{t('panel.detach')}
						</MenuItem>
					{:else}
						<MenuItem
							icon={ListTree}
							disabled={detail.subtasks.length > 0}
							onselect={() => (adopting = true)}
						>
							{t('panel.makeSubtask')}
						</MenuItem>
					{/if}
					<MenuSeparator />
					<MenuItem icon={Trash2} danger onselect={() => void remove()}>
						{t('panel.delete')}
					</MenuItem>
				{/if}
			</Menu>
			{#if mode === 'drawer'}
				<IconButton
					icon={X}
					label={core('common.close')}
					shortcut="Esc"
					class="-mr-2"
					onclick={() => void taskPanel.close()}
				/>
			{/if}
		</div>
	</header>

	<div bind:this={scroller} class="min-h-0 flex-1 overflow-y-auto overscroll-contain">
		{#if detail.deleted || detail.error}
			{#if detail.deleted || isApiError(detail.error, 'not_found')}
				<EmptyState
					title={detail.deleted ? t('panel.deleted') : t('panel.notFound')}
					description={detail.deleted ? t('panel.deletedHint') : t('panel.notFoundHint')}
				>
					{#if mode === 'drawer'}
						<Button onclick={() => void taskPanel.close()}>{core('common.close')}</Button>
					{:else}
						<Button href="/">{core('project.backToProjects')}</Button>
					{/if}
				</EmptyState>
			{:else}
				<ErrorState error={detail.error} onretry={() => void detail.load()} />
			{/if}
		{:else if !ready || !task || taskId === undefined}
			<div
				class="flex flex-col gap-3 px-4 py-6 sm:px-6 {mode === 'page' ? 'mx-auto max-w-6xl' : ''}"
				aria-busy="true"
			>
				{#if summary}
					<h2 class="pl-9 text-xl leading-7 font-semibold tracking-tight">
						<TaskTitle task={summary} wrap />
					</h2>
				{:else}
					<Skeleton class="h-7 w-2/3" />
				{/if}
				<Skeleton class="h-20 w-full" />
				<Skeleton class="mt-4 h-24 w-full" />
			</div>
		{:else}
			<div class="px-4 sm:px-6">
				<div class="@container/panel {mode === 'page' ? 'mx-auto max-w-6xl' : ''}">
					<div
						class="grid grid-cols-[minmax(0,1fr)] gap-x-10 pt-5 pb-10 max-sm:pb-[calc(2.5rem+var(--safe-bottom))] @4xl/panel:grid-cols-[minmax(0,1fr)_19rem]"
					>
						<div class="flex items-start gap-2.5">
							{#if followsSubtasks(task)}
								{const name = $derived(currentProject.status(task.status_id)?.name ?? '')}
								<span class="mt-0.5 shrink-0" data-status-mark>
									<Tooltip text="{name}: {core('status.follows')}">
										<StatusDot
											category={task.status_category}
											color={currentProject.status(task.status_id)?.color}
											size={24}
											label={name}
										/>
									</Tooltip>
								</span>
							{:else}
								<button
									type="button"
									role="checkbox"
									aria-checked={done}
									disabled={!panel.canEdit}
									aria-label={done ? t('panel.markOpen') : t('panel.markDone')}
									title={done ? t('panel.markOpen') : t('panel.markDone')}
									class="group/tick relative mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full border-2 transition-[background-color,border-color,transform,color] duration-150 before:absolute before:-inset-2.5 active:scale-90 disabled:pointer-events-none {done
										? 'border-success bg-success text-white'
										: 'border-line-strong text-transparent hover:border-success hover:text-success'}"
									onclick={() => void panel.toggle(task)}
								>
									<Check
										size={14}
										strokeWidth={3.2}
										aria-hidden="true"
										class={done ? 'animate-pop-in' : ''}
									/>
								</button>
							{/if}
							<TitleField {task} {parent} />
						</div>

						<div
							class="mt-4 @4xl/panel:col-start-2 @4xl/panel:row-span-2 @4xl/panel:row-start-1 @4xl/panel:mt-0 @4xl/panel:border-l @4xl/panel:border-line @4xl/panel:pl-6"
						>
							<Properties {task} />
						</div>

						<div class="mt-5 flex min-w-0 flex-col gap-6">
							<NeedNote {task} onremove={() => void remove()} />
							{#if detail.openBlockers.length && !done && !task.not_needed}
								{const first = $derived(detail.openBlockers[0])}
								<p
									class="flex items-center gap-2 rounded-lg bg-warning-soft px-3 py-2 text-[0.8125rem] text-warning-text"
								>
									<Ban size={15} class="shrink-0" aria-hidden="true" />
									<span class="min-w-0 truncate">
										{t('blocked.waits')}
										{#if isRestricted(first)}
											<span class="font-semibold">{first.ref}</span>
										{:else}
											<a href={panel.href(first.ref)} class="font-semibold hover:underline">
												{titleOf(first, undefined, { max: 40 })}
											</a>
										{/if}
										{#if detail.openBlockers.length > 1}
											{t('blocked.more', { count: detail.openBlockers.length - 1 })}
										{/if}
									</span>
								</p>
							{/if}

							<Description {task} />

							{#if shows('decisions')}
								<Section
									id="decisions"
									title={t('decisions.title')}
									count={detail.counts.decisions}
									meta={task.open_decision_count
										? t('decisions.open', { count: task.open_decision_count })
										: null}
								>
									<Decisions.default {taskId} heading={false} />
								</Section>
							{/if}
							{#if shows('subtasks')}<Subtasks {task} />{/if}
							{#if shows('shopping')}
								<Section
									id="shopping"
									title={t('shopping.title')}
									count={detail.counts.shopping}
									meta={shoppingMeta}
								>
									<Shopping.default {taskId} heading={false} />
								</Section>
							{/if}
							{#if shows('commissions')}
								<Section
									id="commissions"
									title={t('commissions.title')}
									count={detail.counts.commissions}
									meta={task.commission_open_count
										? t('commissions.open', { count: task.commission_open_count })
										: null}
								>
									<Commissions.default {taskId} heading={false} href={panel.href} />
								</Section>
							{/if}
							{#if shows('dependencies')}<Dependencies {taskId} />{/if}
							{#if shows('files')}
								<Attachments {task} {uploads} onpick={() => picker?.click()} />
							{/if}

							{#if panel.canEdit && addable.length}
								<div
									class="-ml-2.5 flex flex-wrap gap-y-1"
									role="group"
									aria-label={t('panel.add')}
								>
									<span
										class="flex items-center px-2.5 text-[0.8125rem] text-subtle"
										aria-hidden="true"
									>
										{core('common.add')}
									</span>
									{#each addable as s (s.id)}
										<Button size="sm" variant="ghost" icon={s.icon} onclick={() => void want(s.id)}>
											{s.label}
										</Button>
									{/each}
								</div>
							{/if}

							<div class="border-t border-line pt-5"><Timeline {task} /></div>
						</div>
					</div>
				</div>
			</div>
		{/if}
	</div>

	{#if depth > 0 && !onEditor && panel.canEdit && ready}
		<div
			class="pointer-events-none absolute inset-2 z-20 flex animate-fade-in items-center justify-center rounded-xl border-2 border-dashed border-accent bg-surface/85"
		>
			<p class="flex items-center gap-2 text-sm font-semibold text-accent-text">
				<Paperclip size={18} aria-hidden="true" />
				{t('files.drop')}
			</p>
		</div>
	{/if}
</div>

<input
	bind:this={picker}
	type="file"
	multiple
	class="hidden"
	tabindex="-1"
	aria-hidden="true"
	onchange={(e) => {
		upload(e.currentTarget.files ? [...e.currentTarget.files] : null);
		e.currentTarget.value = '';
	}}
/>

{#if task}
	<Dialog bind:open={adopting} title={t('panel.makeSubtask')} size="sm">
		<TaskPicker
			label={t('panel.makeSubtaskHint')}
			projectId={task.project_id}
			filter={(x) => x.parent_id === null && x.id !== taskId}
			onpick={(x) => void adopt(x)}
		/>
	</Dialog>
{/if}
