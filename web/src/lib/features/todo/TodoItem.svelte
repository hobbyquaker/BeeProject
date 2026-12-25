<script lang="ts">
	/**
	 * One actionable task. The first of the list is drawn large, with its reason as a sentence
	 * and its actions as buttons; the others are rows. It stays one component, so a row that
	 * moves up to the top turns into the large card in place.
	 */
	import { ListChecks, Play, UserPlus } from '@lucide/svelte';
	import type { TodoNext } from '$lib/api';
	import {
		Assignees,
		Avatar,
		Badge,
		Button,
		IconButton,
		PriorityIcon,
		StatusDot
	} from '$lib/components/ui';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { followsSubtasks } from '$lib/features/task/status';
	import { t as core } from '$lib/i18n/index.svelte';
	import { canEditIn, statusOf } from '$lib/stores/allProjects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import DoneButton from './DoneButton.svelte';
	import DoneIcon from './DoneIcon.svelte';
	import DueLabel from './DueLabel.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import ReasonLine from './ReasonLine.svelte';
	import TaskHints from './TaskHints.svelte';
	import type { TodoList } from './todo.svelte';

	interface Props {
		list: TodoList;
		entry: TodoNext;
		/** 1 is the top. */
		rank: number;
	}
	let { list, entry, rank }: Props = $props();

	const task = $derived(entry.task);
	const busy = $derived(list.busy(task.id));
	const ticked = $derived(busy === 'finish');
	const active = $derived(task.status_category === 'active');
	/** With subtasks it is them that are started and ticked off. */
	const follows = $derived(followsSubtasks(task));
	const canEdit = $derived(canEditIn(task.project_id));
	const status = $derived(statusOf(task.status_id));
	const done = () => void list.finish(task);
	const start = () => void list.start(task);
	const take = () => void list.take(task);
</script>

{#snippet title(cls: string)}
	<a
		href={taskPanel.href(task.ref)}
		data-todo-link
		class="{cls} text-fg outline-none after:absolute after:inset-0 after:rounded-[inherit] focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring {ticked
			? 'text-muted line-through decoration-success decoration-2'
			: ''}"
	>
		<!-- A subtask is named with its parent: "Gästezimmer: Wände streichen" (item 47). -->
		<TaskTitle
			{task}
			parent={entry.parent}
			wrap
			parentClass={ticked ? '' : 'text-muted font-normal'}
		/>
	</a>
{/snippet}

{#if rank === 1}
	<article
		class="relative overflow-hidden rounded-2xl border border-accent/55 bg-surface shadow-md transition-[box-shadow,opacity] duration-200 hover:shadow-lg {ticked
			? 'opacity-70'
			: ''}"
	>
		<div
			class="pointer-events-none absolute inset-0 bg-gradient-to-br from-accent-soft to-transparent to-55%"
			aria-hidden="true"
		></div>
		<div class="absolute inset-y-0 left-0 w-1.5 bg-accent" aria-hidden="true"></div>
		<div class="relative flex flex-col gap-4 py-5 pr-5 pl-6 sm:py-6 sm:pr-6 sm:pl-8">
			<div class="flex flex-col gap-2">
				<div class="flex items-center justify-between gap-3">
					<p
						class="flex items-center gap-2 text-xs font-semibold tracking-wide text-accent-text uppercase"
					>
						{#if active}<StatusDot category="active" color={status?.color} />{/if}
						{active ? t('todo.heroActive') : t('todo.hero')}
					</p>
					<Assignees users={task.assignees} size="md" tooltip />
				</div>
				<h2 class="text-xl leading-snug font-semibold tracking-tight sm:text-2xl">
					{@render title('')}
				</h2>
				<div class="flex items-start gap-2 text-[0.9375rem] leading-6 text-fg">
					<PriorityIcon priority={entry.effective_priority} size={17} class="mt-[0.2rem]" />
					<ReasonLine {entry} full />
				</div>
			</div>
			<div class="flex flex-wrap items-center gap-x-4 gap-y-2">
				<TaskMark {task} class="relative z-10" />
				{#if task.due_date}<DueLabel date={task.due_date} />{/if}
				<TaskHints {task} />
			</div>
			{#if canEdit}
				<div class="relative z-10 flex flex-wrap items-center gap-2 self-start">
					{#if follows}
						<Button variant="primary" icon={ListChecks} href={taskPanel.href(task.ref)}>
							{t('todo.openSubtasks')}
						</Button>
					{:else if active}
						<Button
							variant="primary"
							class="group/done"
							icon={DoneIcon}
							loading={busy === 'finish'}
							disabled={!!busy}
							aria-label={t('todo.doneLabel', { ref: task.ref })}
							onclick={done}
						>
							{t('todo.done')}
						</Button>
					{:else}
						<Button
							variant="primary"
							icon={Play}
							loading={busy === 'start'}
							disabled={!!busy}
							aria-label={t('todo.startLabel', { ref: task.ref })}
							onclick={start}
						>
							{t('todo.start')}
						</Button>
						<Button
							class="group/done"
							icon={DoneIcon}
							loading={busy === 'finish'}
							disabled={!!busy}
							aria-label={t('todo.doneLabel', { ref: task.ref })}
							onclick={done}
						>
							{t('todo.done')}
						</Button>
					{/if}
					{#if task.assignees.length === 0}
						<Button
							variant="ghost"
							icon={UserPlus}
							loading={busy === 'take'}
							disabled={!!busy}
							aria-label={t('todo.assignLabel', { ref: task.ref })}
							onclick={take}
						>
							{t('todo.assign')}
						</Button>
					{/if}
				</div>
			{/if}
		</div>
	</article>
{:else}
	<article
		class="group relative flex items-start gap-3 rounded-xl border py-3 pr-3 pl-3.5 shadow-xs transition-[border-color,box-shadow,opacity,background-color] duration-300 hover:border-line-strong hover:shadow-sm sm:pl-4
		{list.isFreed(task.id) ? 'border-success bg-success-soft' : 'border-line bg-surface'} {ticked
			? 'opacity-60'
			: ''}"
	>
		<span
			class="w-5 shrink-0 pt-px text-right text-sm leading-5 font-medium text-subtle tabular"
			aria-hidden="true"
		>
			{rank}
		</span>
		{#if follows}
			<span class="flex" title={core('status.follows')}>
				<StatusDot
					category={task.status_category}
					color={status?.color}
					size={20}
					label={status?.name}
				/>
			</span>
		{:else if canEdit}
			<span class="relative z-10 flex">
				<DoneButton
					label={t('todo.doneLabel', { ref: task.ref })}
					{ticked}
					disabled={!!busy}
					onclick={done}
				/>
			</span>
		{/if}
		<div class="min-w-0 flex-1">
			<div class="flex items-start gap-2">
				<PriorityIcon priority={entry.effective_priority} size={15} class="mt-[0.17rem]" />
				<h3 class="min-w-0 text-sm leading-5 font-medium text-pretty">{@render title('')}</h3>
			</div>
			<ReasonLine {entry} class="mt-0.5 text-[0.8125rem] leading-5 text-fg/85" />
			<div class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1">
				<TaskMark {task} class="relative z-10" />
				{#if active}
					<Badge tone="accent" size="sm" dot>{status?.name}</Badge>
				{/if}
				{#if task.due_date}<DueLabel date={task.due_date} />{/if}
				<TaskHints {task} />
			</div>
		</div>
		<div class="relative z-10 flex shrink-0 items-center gap-1 self-center">
			{#if canEdit && !active && !follows}
				<IconButton
					icon={Play}
					size="sm"
					label={t('todo.startLabel', { ref: task.ref })}
					loading={busy === 'start'}
					disabled={!!busy}
					onclick={start}
				/>
			{/if}
			{#if task.assignees.length}
				<span class="flex h-7 min-w-7 items-center justify-center touch:h-10 touch:min-w-10">
					<Assignees users={task.assignees} tooltip />
				</span>
			{:else if canEdit}
				<IconButton
					icon={UserPlus}
					size="sm"
					label={t('todo.assignLabel', { ref: task.ref })}
					loading={busy === 'take'}
					disabled={!!busy}
					onclick={take}
				/>
			{:else}
				<Avatar user={null} tooltip />
			{/if}
		</div>
	</article>
{/if}
