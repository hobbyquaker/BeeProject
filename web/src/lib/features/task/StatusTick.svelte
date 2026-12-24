<script lang="ts">
	/** The status mark of a subtask as its tick: one click is done, another one takes it back. */
	import type { TaskSummary } from '$lib/api';
	import { StatusDot } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { t } from './messages';

	interface Props {
		task: TaskSummary;
		/** Without it (a viewer) it is only the mark. */
		canEdit: boolean;
		size?: number;
		tabindex?: number;
		onclick: () => void;
	}
	let { task, canEdit, size = 17, tabindex, onclick }: Props = $props();
	const status = $derived(currentProject.status(task.status_id));
</script>

{#if canEdit}
	<button
		type="button"
		role="checkbox"
		aria-checked={task.status_category === 'done'}
		class="relative z-1 flex size-5 shrink-0 items-center justify-center rounded-full transition-transform before:absolute before:-inset-2 hover:scale-110 active:scale-95 touch:before:-inset-y-3 touch:before:-right-5 touch:before:-left-1"
		aria-label="{task.title}: {t('panel.markDone')}"
		{tabindex}
		{onclick}
	>
		<StatusDot category={task.status_category} color={status?.color} {size} label="" />
	</button>
{:else}
	<StatusDot category={task.status_category} color={status?.color} {size} label={status?.name} />
{/if}
