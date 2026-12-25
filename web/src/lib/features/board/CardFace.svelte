<script lang="ts">
	/**
	 * What a card shows. It stays calm: the ref and the title always; labels, dates, progress
	 * and the small counters only when there is something to say.
	 */
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import ChecklistProgress from '$lib/features/task/ChecklistProgress.svelte';
	import RepeatMark from '$lib/features/task/RepeatMark.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import {
		CalendarDays,
		CircleHelp,
		Handshake,
		Hourglass,
		ListChecks,
		MessageSquare,
		Paperclip,
		ShoppingCart
	} from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Assignees, LabelChip, PriorityIcon, Tooltip } from '$lib/components/ui';
	import { providerShort, providerText } from '$lib/features/contractors/provider';
	import { daysFromToday, formatDate, formatDay } from '$lib/i18n/index.svelte';
	import { labelOf } from '$lib/stores/allProjects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { allLabelIds } from '$lib/utils/labels';
	import { isOver } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import BlockersTip from './BlockersTip.svelte';
	import { openBlockers } from './blockers';
	import { m } from './messages';
	import { waitingFor } from './model';

	interface Props {
		task: TaskSummary;
		/** The task of a subtask, whose card is smaller. */
		parent?: TaskSummary;
		tips?: boolean;
	}
	let { task, parent, tips = true }: Props = $props();
	const small = $derived(task.parent_id !== null);

	const MAX_LABELS = 3;
	const done = $derived(isOver(task));
	const labels = $derived(
		allLabelIds(task)
			.map(labelOf)
			.filter((l) => l !== undefined)
	);
	const dueIn = $derived(task.due_date ? daysFromToday(task.due_date) : null);
	const overdue = $derived(!done && dueIn !== null && dueIn < 0);
	const dueSoon = $derived(!done && dueIn !== null && dueIn >= 0 && dueIn <= 1);
	/** Whose blockers hold this up: its own, or those of the task it belongs to. */
	const waiting = $derived(waitingFor(task, parent, tasks));
	/** Somebody booked is on it: named, so the card does not look like work of one's own. */
	const provider = $derived(done ? null : task.commissioned);

	const counters = $derived(
		[
			{
				n: task.open_decision_count,
				icon: CircleHelp,
				text: m('board.card.decisions', { count: task.open_decision_count }),
				strong: true
			},
			{
				n: task.shopping_open_count,
				icon: ShoppingCart,
				text: m('board.card.shopping', { count: task.shopping_open_count }),
				strong: false
			},
			{
				n: task.commission_open_count - (provider ? 1 : 0),
				icon: Handshake,
				text: m('board.card.commissions', {
					count: task.commission_open_count - (provider ? 1 : 0)
				}),
				strong: false
			},
			{
				n: task.comment_count,
				icon: MessageSquare,
				text: m('board.card.comments', { count: task.comment_count }),
				strong: false
			},
			{
				n: task.attachment_count,
				icon: Paperclip,
				text: m('board.card.attachments', { count: task.attachment_count }),
				strong: false
			}
		].filter((c) => c.n > 0)
	);
	const hasMeta = $derived(
		waiting !== null ||
			task.not_needed !== null ||
			provider !== null ||
			task.due_date !== null ||
			task.repeat !== null ||
			task.subtask_count > 0 ||
			task.checklist_count > 0 ||
			counters.length > 0
	);
	// Only a picture to show: it tucks in under the title instead of opening a row of its own.
	const hasFooter = $derived(hasMeta || (task.assignees.length > 0 && !small));
</script>

<div class="flex items-center gap-1.5 pr-6">
	<PriorityIcon priority={task.priority} size={14} />
	<TaskMark {task} {done} tip={tips} />
</div>

{#if small}
	<!-- A small card keeps its person next to the title: no row only for a picture. -->
	<div class="flex items-end gap-2">
		<p
			class="line-clamp-3 min-w-0 flex-1 text-[0.8125rem] leading-5 font-medium break-words {done
				? 'text-muted'
				: 'text-fg'}"
		>
			<span class={task.not_needed ? 'line-through decoration-line-strong' : ''}>
				<TaskTitle
					{task}
					{parent}
					wrap
					cap={28}
					parentClass={done ? '' : 'font-normal text-muted'}
				/>
			</span>
		</p>
		<Assignees users={task.assignees} size="xs" tooltip={tips} class="shrink-0" />
	</div>
{:else}
	<p
		class="mt-1 line-clamp-3 text-sm leading-5 font-medium text-pretty break-words {done
			? 'text-muted'
			: 'text-fg'}"
	>
		<span class={task.not_needed ? 'line-through decoration-line-strong' : ''}>{task.title}</span>
	</p>
{/if}

{#if labels.length > 0}
	<div class="mt-2 flex flex-wrap items-center gap-1">
		{#each labels.slice(0, MAX_LABELS) as label (label.id)}
			<LabelChip {label} size="sm" class="max-w-[9rem]" />
		{/each}
		{#if labels.length > MAX_LABELS}
			<Tooltip
				text={labels
					.slice(MAX_LABELS)
					.map((l) => l.name)
					.join(', ')}
				disabled={!tips}
			>
				<span class="text-[0.6875rem] font-medium text-subtle">
					{m('board.card.moreLabels', { count: labels.length - MAX_LABELS })}
				</span>
			</Tooltip>
		{/if}
	</div>
{/if}

{#if hasFooter}
	<div
		class="flex min-h-6 items-center gap-x-2.5 gap-y-1 text-xs text-subtle {hasMeta
			? small
				? 'mt-1'
				: 'mt-2.5'
			: task.assignees.length > 1
				? 'mt-0.5'
				: '-mt-1'}"
	>
		<div class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2.5 gap-y-1">
			{#if task.not_needed}<NotNeeded reason={task.not_needed} tip={tips} />{/if}
			{#if waiting}
				{const forDecision = $derived(waiting.decisions.length > 0)}
				<Tooltip side="bottom" disabled={!tips}>
					{#snippet content()}<BlockersTip
							{waiting}
							inherited={waiting.task.id !== task.id}
						/>{/snippet}
					<!-- svelte-ignore a11y_no_static_element_interactions -->
					<span
						class="inline-flex h-5 items-center gap-1 rounded-full px-1.5 text-[0.6875rem] font-semibold {forDecision
							? 'bg-accent-soft text-accent-text'
							: 'bg-danger-soft text-danger-text'}"
						onpointerenter={() => tips && void openBlockers(waiting.task).catch(() => {})}
					>
						{#if forDecision}
							<CircleHelp size={11} strokeWidth={2.4} aria-hidden="true" />
							{m('board.card.waitsDecision')}
						{:else}
							<Hourglass size={11} strokeWidth={2.4} aria-hidden="true" />
							{m('board.card.blocked')}
						{/if}
					</span>
				</Tooltip>
			{/if}
			{#if task.due_date}
				<Tooltip
					text={m(overdue ? 'board.card.overdue' : 'board.card.due', {
						date: formatDate(task.due_date, 'long')
					})}
					disabled={!tips}
				>
					<span
						class="inline-flex items-center gap-1 whitespace-nowrap tabular {overdue
							? '-mx-1 h-5 rounded-full bg-danger-soft px-1.5 font-semibold text-danger-text'
							: dueSoon
								? 'font-semibold text-warning-text'
								: ''}"
					>
						<CalendarDays size={12} strokeWidth={2} aria-hidden="true" />
						{formatDay(task.due_date)}
					</span>
				</Tooltip>
			{/if}
			<RepeatMark {task} {tips} />
			{#if provider}
				<Tooltip text={providerText(provider)} disabled={!tips}>
					<span class="inline-flex max-w-full min-w-0 items-center gap-1 text-muted">
						<Handshake size={12} strokeWidth={2} class="shrink-0" aria-hidden="true" />
						<span class="truncate">{providerShort(provider)}</span>
					</span>
				</Tooltip>
			{/if}
			{#if task.subtask_count > 0}
				{const allDone = $derived(task.subtask_done_count >= task.subtask_count)}
				<Tooltip
					text={m('board.card.subtasks', {
						done: task.subtask_done_count,
						count: task.subtask_count
					})}
					disabled={!tips}
				>
					<span
						class="inline-flex items-center gap-1 whitespace-nowrap tabular {allDone
							? 'text-success-text'
							: ''}"
					>
						<ListChecks size={13} strokeWidth={2} aria-hidden="true" />
						{task.subtask_done_count}/{task.subtask_count}
						<span class="ml-0.5 h-1 w-6 overflow-hidden rounded-full bg-sunken" aria-hidden="true">
							<span
								class="block h-full rounded-full transition-[width] duration-300 ease-out {allDone
									? 'bg-success'
									: 'bg-accent'}"
								style="width: {(task.subtask_done_count / task.subtask_count) * 100}%"
							></span>
						</span>
					</span>
				</Tooltip>
			{/if}
			<ChecklistProgress {task} {tips} />
			{#each counters as c (c.text)}
				<Tooltip text={c.text} disabled={!tips}>
					<span
						class="inline-flex items-center gap-0.5 whitespace-nowrap tabular {c.strong
							? 'text-accent-text'
							: ''}"
					>
						<c.icon size={12} strokeWidth={2} aria-hidden="true" />
						{c.n}
					</span>
				</Tooltip>
			{/each}
		</div>
		{#if !small}
			<Assignees users={task.assignees} size="sm" tooltip={tips} class="shrink-0 self-end" />
		{/if}
	</div>
{/if}
