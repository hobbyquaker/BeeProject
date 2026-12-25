<script lang="ts">
	/**
	 * How far the tick boxes in a task's description are: "3/19 done" beside a small ring. The
	 * subtasks have a bar and no word, so the two can stand next to each other. Nothing without boxes.
	 */
	import { CircleCheck } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Tooltip } from '$lib/components/ui';
	import { checklistText } from './checklist';
	import { t } from './messages';

	interface Props {
		task: Pick<TaskSummary, 'checklist_count' | 'checklist_done_count'>;
		tips?: boolean;
		/** In the muted colour until everything is ticked; otherwise in the colour around it. */
		muted?: boolean;
		class?: string;
	}
	let { task, tips = true, muted = false, class: className = '' }: Props = $props();

	const count = $derived(task.checklist_count);
	const done = $derived(task.checklist_done_count);
	const all = $derived(done >= count);
	const label = $derived(checklistText(task) ?? '');

	const R = 5;
	const LENGTH = 2 * Math.PI * R;
</script>

{#if count > 0}
	<Tooltip text={label} disabled={!tips}>
		<span
			class="inline-flex items-center gap-1 whitespace-nowrap tabular {all
				? 'text-success-text'
				: muted
					? 'text-muted'
					: ''} {className}"
		>
			{#if all}
				<CircleCheck size={13} strokeWidth={2.2} class="shrink-0" aria-hidden="true" />
			{:else}
				<svg
					viewBox="0 0 13 13"
					class="size-[13px] shrink-0 -rotate-90"
					fill="none"
					stroke-width="2"
					aria-hidden="true"
				>
					<circle cx="6.5" cy="6.5" r={R} class="stroke-line-strong" />
					{#if done > 0}
						<circle
							cx="6.5"
							cy="6.5"
							r={R}
							class="stroke-accent transition-[stroke-dasharray] duration-300 ease-out"
							stroke-dasharray="{(done / count) * LENGTH} {LENGTH}"
						/>
					{/if}
				</svg>
			{/if}
			<span aria-hidden="true">{t('checklist.short', { done, count })}</span>
			<span class="sr-only">{label}</span>
		</span>
	</Tooltip>
{/if}
