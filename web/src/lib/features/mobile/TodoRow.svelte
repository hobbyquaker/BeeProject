<script lang="ts">
	/**
	 * A task to do, for the thumb: a big circle to tick it off, the title, why it is up. A tap on
	 * the row opens it, a swipe does the same as the circle and the "start" button. The first one
	 * has its buttons in the open.
	 */
	import { Check, ChevronDown, ListChecks, Play, UserPlus } from '@lucide/svelte';
	import { slide } from 'svelte/transition';
	import { prefersReducedMotion } from 'svelte/motion';
	import type { Id, TaskSummary, TodoNext } from '$lib/api';
	import { Assignees, Avatar, Button, PriorityIcon, StatusDot, toast } from '$lib/components/ui';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { settleStatus } from '$lib/features/contractors/taskdone';
	import { followsSubtasks, toggleTarget } from '$lib/features/task/status';
	import DoneIcon from '$lib/features/todo/DoneIcon.svelte';
	import DueLabel from '$lib/features/todo/DueLabel.svelte';
	import TaskHints from '$lib/features/todo/TaskHints.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { t as todo } from '$lib/features/todo/messages';
	import type { TodoList } from '$lib/features/todo/todo.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { canEditIn, projectOf, statusOf } from '$lib/stores/allProjects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { shortReason } from './reason';
	import SwipeRow from './SwipeRow.svelte';
	import Tick from './Tick.svelte';

	interface Props {
		list: TodoList;
		entry: TodoNext;
		first: boolean;
		/** Everybody's tasks are shown, so say whose it is. */
		showPerson: boolean;
	}
	let { list, entry, first, showPerson }: Props = $props();

	const task = $derived(entry.task);
	const busy = $derived(list.busy(task.id));
	const ticked = $derived(busy === 'finish');
	const active = $derived(task.status_category === 'active');
	/** With subtasks it is them that are ticked off. */
	const follows = $derived(followsSubtasks(task));
	const canEdit = $derived(canEditIn(task.project_id));
	const status = $derived(statusOf(task.status_id));
	const reason = $derived(shortReason(entry, status?.name));

	let open = $state(false);
	const subtasks = $derived(open ? tasks.subtasksOf(task.id) : []);

	/** Where a subtask came from, for taking the tick back. */
	const before = new Map<Id, Id>();

	async function toggle(sub: TaskSummary) {
		const to = toggleTarget(sub, projectOf(sub.project_id)?.statuses ?? [], before.get(sub.id));
		if (!to) return;
		if (to.category === 'done') before.set(sub.id, sub.status_id);
		try {
			const saved = await tasks.update(
				sub.id,
				{ status_id: to.id },
				{ status_id: to.id, status_category: to.category }
			);
			void settleStatus(sub, saved);
		} catch (e) {
			toast.error(e);
		}
	}
</script>

<SwipeRow
	class="rounded-2xl"
	right={canEdit && !follows && !busy
		? { icon: Check, label: t('todo.finish'), tone: 'success', run: () => void list.finish(task) }
		: null}
	left={canEdit && !follows && !busy && !active
		? { icon: Play, label: todo('todo.start'), tone: 'accent', run: () => void list.start(task) }
		: null}
>
	<article
		class="relative rounded-2xl border transition-colors duration-300 {list.isFreed(task.id)
			? 'border-success bg-success-soft'
			: first
				? 'border-accent bg-surface'
				: 'border-line bg-surface'}"
	>
		{#if first}
			<div
				class="pointer-events-none absolute inset-0 rounded-[inherit] bg-gradient-to-br from-accent-soft to-transparent to-70%"
				aria-hidden="true"
			></div>
		{/if}
		<div class="relative flex items-start">
			{#if follows}
				<span class="flex w-14 shrink-0 justify-center pt-3.5" title={core('status.follows')}>
					<StatusDot
						category={task.status_category}
						color={status?.color}
						size={28}
						label={status?.name}
					/>
				</span>
			{:else if canEdit}
				<Tick
					class="z-10"
					{ticked}
					disabled={!!busy}
					label={todo('todo.doneLabel', { ref: task.ref })}
					onclick={() => void list.finish(task)}
				/>
			{/if}
			<div
				class="min-w-0 flex-1 py-3.5 {canEdit || follows ? '' : 'pl-4'} {ticked
					? 'opacity-55'
					: ''}"
			>
				{#if first}
					<p class="mb-0.5 text-xs font-semibold text-accent-text">
						{active ? t('todo.running') : t('todo.now')}
					</p>
				{/if}
				<h3
					class="leading-snug text-pretty [overflow-wrap:anywhere] {first
						? 'text-lg font-semibold tracking-tight'
						: 'text-base font-medium'}"
				>
					<a
						href={taskPanel.href(task.ref)}
						class="text-fg outline-none [-webkit-touch-callout:none] after:absolute after:inset-0 after:rounded-2xl focus-visible:after:outline-2 focus-visible:after:outline-ring {ticked
							? 'line-through decoration-success decoration-2'
							: ''}"
					>
						<TaskTitle {task} parent={entry.parent} wrap parentClass="text-muted font-normal" />
					</a>
				</h3>
				<!-- Only to read: the whole row is one target, small links in it would be hit by accident. -->
				<div class="pointer-events-none mt-1 flex flex-col gap-1.5">
					{#if reason}
						<p class="text-sm leading-snug text-pretty text-muted">{reason}</p>
					{/if}
					<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-muted">
						<PriorityIcon priority={entry.effective_priority} size={15} />
						<TaskMark {task} tip={false} />
						{#if active && !first}
							<span class="inline-flex items-center gap-1.5">
								<StatusDot category="active" color={status?.color} size={13} label="" />
								{status?.name}
							</span>
						{/if}
						{#if task.due_date}<DueLabel date={task.due_date} />{/if}
						<TaskHints {task} />
					</div>
				</div>
			</div>
			<div class="flex shrink-0 flex-col items-center pt-3 pr-3">
				{#if task.assignees.length === 0}
					<Avatar user={null} size="md" class="pointer-events-none" />
				{:else if showPerson || task.assignees.length > 1}
					<!-- In "mine" a shared task says who else is on it. -->
					<Assignees
						users={task.assignees}
						size={task.assignees.length > 1 ? 'sm' : 'md'}
						class="pointer-events-none"
					/>
				{/if}
			</div>
			{#if task.subtask_count > 0}
				<button
					type="button"
					class="relative z-10 flex size-12 shrink-0 items-center justify-center self-center text-muted active:text-fg"
					aria-expanded={open}
					aria-label={t(open ? 'todo.subtasksHide' : 'todo.subtasks', { title: task.title })}
					onclick={() => (open = !open)}
				>
					<ChevronDown
						size={22}
						class="transition-transform duration-200 {open ? 'rotate-180' : ''}"
						aria-hidden="true"
					/>
				</button>
			{/if}
		</div>

		{#if first && canEdit}
			<div class="relative z-10 flex flex-wrap gap-2 px-4 pb-4">
				{#if follows}
					<Button
						variant="primary"
						class="flex-auto"
						icon={ListChecks}
						aria-expanded={open}
						onclick={() => (open = !open)}
					>
						{t(open ? 'todo.foldSubtasks' : 'todo.openSubtasks')}
					</Button>
				{:else if active}
					<Button
						variant="primary"
						class="group/done flex-auto"
						icon={DoneIcon}
						loading={ticked}
						disabled={!!busy}
						aria-label={todo('todo.doneLabel', { ref: task.ref })}
						onclick={() => void list.finish(task)}
					>
						{todo('todo.done')}
					</Button>
				{:else}
					<Button
						variant="primary"
						class="flex-1"
						icon={Play}
						loading={busy === 'start'}
						disabled={!!busy}
						aria-label={todo('todo.startLabel', { ref: task.ref })}
						onclick={() => void list.start(task)}
					>
						{todo('todo.start')}
					</Button>
				{/if}
				{#if task.assignees.length === 0}
					<Button
						class="flex-1"
						icon={UserPlus}
						loading={busy === 'take'}
						disabled={!!busy}
						aria-label={todo('todo.assignLabel', { ref: task.ref })}
						onclick={() => void list.take(task)}
					>
						{todo('todo.assign')}
					</Button>
				{/if}
			</div>
		{/if}

		{#if open}
			<ul
				class="relative z-10 mx-3 border-t border-line pb-1"
				transition:slide={{ duration: prefersReducedMotion.current ? 0 : 180 }}
			>
				{#each subtasks as sub (sub.id)}
					{const done = $derived(sub.status_category === 'done')}
					<li class="relative flex items-center">
						<Tick
							small
							class="z-10"
							ticked={done}
							disabled={!canEdit}
							label={t(done ? 'todo.untick' : 'todo.tick', { title: sub.title })}
							onclick={() => void toggle(sub)}
						/>
						<a
							href={taskPanel.href(sub.ref)}
							class="min-w-0 flex-1 py-3 text-[0.9375rem] leading-snug [overflow-wrap:anywhere] after:absolute after:inset-0 {done ||
							sub.not_needed
								? 'text-subtle line-through'
								: 'text-fg'}"
						>
							{sub.title}
						</a>
						{#if sub.not_needed}<NotNeeded reason={sub.not_needed} class="mr-2" />{/if}
						<Assignees users={sub.assignees} size="sm" class="mr-1" />
					</li>
				{/each}
			</ul>
		{/if}
	</article>
</SwipeRow>
