<script lang="ts">
	/** A task that cannot go ahead yet, with the decisions and tasks it waits for as links. */
	import { CircleHelp, Handshake, Hourglass, Lock } from '@lucide/svelte';
	import { isRestricted, type TodoBlocked } from '$lib/api';
	import { Assignees, PriorityIcon, StatusDot, Tooltip } from '$lib/components/ui';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { providerShort } from '$lib/features/contractors/provider';
	import { questionOf } from '$lib/features/decisions/need';
	import { t as core } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import DueLabel from './DueLabel.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import TaskHints from './TaskHints.svelte';

	let { entry }: { entry: TodoBlocked } = $props();
	const task = $derived(entry.task);
	const hasMeta = $derived(
		!!task.due_date ||
			task.subtask_count +
				task.checklist_count +
				task.open_decision_count +
				task.shopping_open_count +
				task.commission_open_count >
				0
	);
	const chip =
		'inline-flex h-6 max-w-full min-w-0 items-center gap-1.5 rounded-md border border-line bg-surface px-2 text-xs text-fg touch:h-9';
</script>

<article
	class="relative flex items-start gap-3 rounded-xl border border-dashed border-line-strong/70 bg-sunken/40 py-3 pr-3 pl-3.5 transition-colors duration-200 hover:border-line-strong hover:bg-sunken sm:pl-4"
>
	<Hourglass size={16} class="mt-0.5 w-5 shrink-0 text-subtle" aria-hidden="true" />
	<div class="min-w-0 flex-1">
		<div class="flex items-start gap-2">
			<PriorityIcon priority={entry.effective_priority} size={15} class="mt-[0.17rem]" />
			<h3 class="min-w-0 text-sm leading-5 font-medium text-pretty">
				<a
					href={taskPanel.href(task.ref)}
					data-todo-link
					class="text-fg/85 outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
				>
					<TaskTitle {task} parent={entry.parent} wrap parentClass="text-muted font-normal" />
				</a>
			</h3>
			<TaskMark {task} class="relative z-10 mt-0.5 ml-auto shrink-0 pl-2" />
		</div>
		<div class="mt-1.5 flex flex-wrap items-center gap-1.5">
			<span class="mr-0.5 text-xs text-muted">{t('blocked.waitsFor')}</span>
			{#each entry.waiting_decisions as d (d.id)}
				{#if d.question === null}
					<span class="{chip} relative z-10 text-muted">
						<Lock size={12} aria-hidden="true" />{questionOf(d)}
					</span>
				{:else}
					<a
						href={taskPanel.href(d.ref, 'decisions')}
						class="{chip} relative z-10 border-dashed border-accent/60! transition-colors hover:bg-raised hover:shadow-xs"
						data-waits-decision
					>
						<CircleHelp size={13} class="shrink-0 text-accent-text" aria-hidden="true" />
						<span class="truncate">{t('blocked.decision', { question: d.question })}</span>
					</a>
				{/if}
			{/each}
			{#each entry.waiting_for as w (w.id)}
				{#if isRestricted(w)}
					<Tooltip text={core('task.restricted')}>
						<span class="{chip} relative z-10 text-muted">
							<Lock size={12} aria-hidden="true" />{w.ref}
							<span class="sr-only">{core('task.restricted')}</span>
						</span>
					</Tooltip>
				{:else}
					<a
						href={taskPanel.href(w.ref)}
						class="{chip} relative z-10 transition-colors hover:border-line-strong hover:bg-raised hover:shadow-xs"
					>
						<StatusDot category={w.status_category} size={12} />
						<TaskMark task={w} tip={false} />
						<span class="min-w-0"><TaskTitle task={w} parentClass="text-muted" /></span>
						{#if w.commissioned}
							<span class="inline-flex min-w-0 items-center gap-1 text-muted">
								<Handshake size={12} class="shrink-0" aria-hidden="true" />
								<span class="truncate">{providerShort(w.commissioned)}</span>
							</span>
						{/if}
					</a>
				{/if}
			{/each}
		</div>
		{#if hasMeta}
			<div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1">
				{#if task.due_date}<DueLabel date={task.due_date} />{/if}
				<TaskHints {task} />
			</div>
		{/if}
	</div>
	{#if task.assignees.length}
		<span class="relative z-10 flex h-7 min-w-7 shrink-0 items-center justify-center self-center">
			<Assignees users={task.assignees} tooltip />
		</span>
	{/if}
</article>
