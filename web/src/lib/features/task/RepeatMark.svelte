<script lang="ts">
	/** A small sign that a task comes back; how often is in the tooltip. Nothing on any other task. */
	import { Repeat } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Tooltip } from '$lib/components/ui';
	import { repeatMark } from './repeat';

	interface Props {
		task: Pick<TaskSummary, 'repeat'>;
		tips?: boolean;
		class?: string;
	}
	let { task, tips = true, class: className = '' }: Props = $props();
	const label = $derived(task.repeat ? repeatMark(task.repeat) : '');
</script>

{#if task.repeat}
	<Tooltip text={label} disabled={!tips}>
		<span class="inline-flex h-4 items-center {className}">
			<Repeat size={12} strokeWidth={2} aria-hidden="true" />
			<span class="sr-only">{label}</span>
		</span>
	</Tooltip>
{/if}
