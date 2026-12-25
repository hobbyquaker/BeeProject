<script lang="ts">
	/** A date of the plan: shown in words, picked in a small month with a few shortcuts. */
	import { isOver } from '$lib/features/decisions/need';
	import type { Task } from '$lib/api';
	import { DatePicker, toast } from '$lib/components/ui';
	import { daysFromToday, formatCountdown, formatDate, formatDay } from '$lib/i18n/index.svelte';
	import { changeDate } from './dates';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import { propButton } from './styles';

	interface Props {
		task: Task;
		field: 'planned_start_date' | 'due_date';
		label: string;
		open?: boolean;
	}
	let { task, field, label, open = $bindable(false) }: Props = $props();
	const panel = usePanel();

	const value = $derived(task[field]);
	const other = $derived(field === 'due_date' ? task.planned_start_date : task.due_date);
	const days = $derived(value ? daysFromToday(value) : 0);
	/** Only an open due date can press. */
	const presses = $derived(field === 'due_date' && !!value && !isOver(task));
	const tone = $derived(
		!presses ? '' : days < 0 ? 'text-danger-text' : days <= 2 ? 'text-warning-text' : ''
	);
	function set(date: string | null) {
		const change = changeDate(task, field, date);
		void panel.detail.update(change, change);
		const moved = field === 'due_date' ? change.planned_start_date : change.due_date;
		if (moved)
			toast.info(
				t(field === 'due_date' ? 'date.movedStart' : 'date.movedDue', { date: formatDate(moved) })
			);
	}
</script>

{#snippet text()}
	{#if value}
		<span class="truncate {tone}" title={formatDate(value, 'long')}>
			{formatDay(value)}
			{#if presses && Math.abs(days) > 1}
				<span class="text-[0.8125rem] {tone ? 'opacity-80' : 'text-subtle'}">
					· {days < 0 ? t('prop.overdue') : formatCountdown(value)}
				</span>
			{/if}
		</span>
	{:else}
		<span class="text-subtle">–</span>
	{/if}
{/snippet}

{#if panel.canEdit}
	<DatePicker bind:open {value} {label} marked={other} onchange={(date) => set(date || null)}>
		{#snippet trigger(props)}
			<button
				{...props}
				type="button"
				class={propButton}
				aria-label="{label}: {value ? formatDate(value, 'long') : t('prop.none')}"
			>
				{@render text()}
			</button>
		{/snippet}
	</DatePicker>
{:else}
	<span class="flex h-8 min-w-0 items-center text-sm">{@render text()}</span>
{/if}
