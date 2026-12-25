<script lang="ts">
	/** Small signs of what else belongs to a task: that it repeats, a checklist, an open decision, things to buy, bookings. */
	import { CircleHelp, Handshake, ListChecks, ShoppingCart } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Badge, Tooltip } from '$lib/components/ui';
	import ChecklistProgress from '$lib/features/task/ChecklistProgress.svelte';
	import RepeatMark from '$lib/features/task/RepeatMark.svelte';
	import { t } from './messages';

	let { task }: { task: TaskSummary } = $props();

	const counts = $derived(
		[
			{
				id: 'subtasks',
				icon: ListChecks,
				show: task.subtask_count > 0,
				text: `${task.subtask_done_count}/${task.subtask_count}`,
				label: t('hint.subtasks', { done: task.subtask_done_count, total: task.subtask_count })
			},
			{
				id: 'shopping',
				icon: ShoppingCart,
				show: task.shopping_open_count > 0,
				text: String(task.shopping_open_count),
				label: t('hint.shopping', { count: task.shopping_open_count })
			},
			{
				id: 'commission',
				icon: Handshake,
				show: task.commission_open_count > 0,
				text: String(task.commission_open_count),
				label: t('hint.commission', { count: task.commission_open_count })
			}
		].filter((c) => c.show)
	);
</script>

{#if task.open_decision_count > 0}
	<Badge tone="warning" icon={CircleHelp}>{t('hint.decision')}</Badge>
{/if}
<RepeatMark {task} class="relative z-10 text-muted" />
<ChecklistProgress {task} muted class="relative z-10 text-xs" />
{#each counts as c (c.id)}
	<Tooltip text={c.label}>
		<span class="relative z-10 inline-flex items-center gap-1 text-xs text-muted tabular">
			<c.icon size={13} strokeWidth={1.9} aria-hidden="true" />
			<span aria-hidden="true">{c.text}</span>
			<span class="sr-only">{c.label}</span>
		</span>
	</Tooltip>
{/each}
