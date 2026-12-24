<script lang="ts">
	/**
	 * The dot at the end of a card in the focused graph. Drag it onto the task that comes next, or
	 * press it (also with the keyboard) and choose that task from the list. The dragging itself is
	 * the graph's, which knows where the other cards are.
	 */
	import { ArrowDown, ArrowRight } from '@lucide/svelte';
	import type { Id, TaskSummary } from '$lib/api';
	import { Popover } from '$lib/components/ui';
	import TaskPicker from '$lib/features/task/TaskPicker.svelte';
	import type { Connector } from './connect.svelte';
	import { portOf } from './focus';
	import { t } from './messages';

	interface Props {
		task: TaskSummary;
		x: number;
		y: number;
		/** The zoom: the dot keeps its size on the screen. */
		k: number;
		vertical: boolean;
		connector: Connector;
		/** Its card is pointed at, or the arrow is being drawn from here. */
		lit: boolean;
		dim: boolean;
		selectable: (id: Id) => boolean;
	}
	let { task, x, y, k, vertical, connector, lit, dim, selectable }: Props = $props();

	let open = $state(false);
	const failed = $derived(connector.problem?.from === task.id ? connector.problem.text : null);
	const Arrow = $derived(vertical ? ArrowDown : ArrowRight);
	const at = $derived(portOf({ x, y }, vertical));

	async function pick(other: TaskSummary) {
		if (await connector.link(task.id, other.id, { inList: true })) open = false;
	}
	$effect(() => {
		if (open) connector.problem = null;
	});
</script>

<div
	class="absolute top-0 left-0 transition-[opacity,transform] duration-200 ease-out {dim
		? 'opacity-25'
		: ''} {lit || open ? 'z-10' : ''}"
	style="transform:translate({at.x}px,{at.y}px) scale({1 / Math.max(k, 0.4)})"
>
	<Popover
		bind:open
		align={vertical ? 'center' : 'start'}
		label={t('graph.next', { title: task.title })}
	>
		{#snippet trigger(props)}
			<button
				{...props}
				type="button"
				data-port={task.id}
				class="group/port absolute flex size-7 -translate-1/2 cursor-crosshair items-center justify-center rounded-full outline-none touch:size-11"
				aria-label={t('graph.next', { title: task.title })}
				title={t('graph.port')}
			>
				<span
					class="flex items-center justify-center rounded-full border shadow-xs transition-[width,height,background-color] duration-150 group-hover/port:size-5.5 group-hover/port:border-accent group-hover/port:bg-accent group-hover/port:text-on-accent group-focus-visible/port:size-5.5 group-focus-visible/port:ring-[3px] group-focus-visible/port:ring-ring {lit ||
					open
						? 'size-5.5 border-accent bg-accent text-on-accent'
						: 'size-3 border-subtle bg-raised text-transparent touch:size-5 touch:text-muted'}"
				>
					<Arrow size={13} strokeWidth={2.5} aria-hidden="true" />
				</span>
			</button>
		{/snippet}
		<TaskPicker
			label={t('graph.next', { title: task.title })}
			projectId={task.project_id}
			filter={(x) => selectable(x.id)}
			error={failed}
			busy={connector.saving !== null}
			onpick={(x) => void pick(x)}
		/>
	</Popover>
</div>
