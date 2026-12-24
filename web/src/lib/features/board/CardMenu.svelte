<script lang="ts">
	/**
	 * The move menu of one card. Mounted only for the card whose menu is open, so a board with
	 * hundreds of cards does not carry hundreds of menus.
	 */
	import {
		ArrowDownToLine,
		ArrowUpToLine,
		CornerLeftUp,
		Ellipsis,
		GitFork,
		Move,
		PanelRightOpen
	} from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import type { TaskSummary } from '$lib/api';
	import {
		IconButton,
		Menu,
		MenuItem,
		MenuLabel,
		MenuSeparator,
		StatusDot
	} from '$lib/components/ui';
	import { graphHref } from '$lib/features/graph/links';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { getBoard } from './context';
	import { m } from './messages';

	let { task, onclose }: { task: TaskSummary; onclose: () => void } = $props();

	const board = getBoard();
	const parent = $derived(board.parentOf(task));
	let open = $state(true);
	let closed = false;

	$effect(() => {
		if (!open && !closed) {
			closed = true;
			onclose();
		}
	});
</script>

<Menu bind:open align="end" class="max-w-80">
	{#snippet trigger(props)}
		<IconButton
			{...props}
			icon={Ellipsis}
			size="sm"
			label={m('board.card.menu', { ref: task.ref })}
			tooltip={false}
			class="bg-surface"
		/>
	{/snippet}
	<MenuItem icon={PanelRightOpen} onselect={() => board.open(task)}>
		{m('board.menu.open')}
	</MenuItem>
	{#if parent}
		<MenuItem icon={CornerLeftUp} onselect={() => board.open(parent)}>
			{m('board.menu.openParent', { title: parent.title })}
		</MenuItem>
	{/if}
	{#if task.subtask_count > 0}
		<MenuItem icon={GitFork} onselect={() => void goto(graphHref(task.ref))}>
			{m('board.menu.graph')}
		</MenuItem>
	{/if}
	<MenuSeparator />
	<MenuLabel>{m(parent ? 'board.menu.setStatus' : 'board.menu.moveTo')}</MenuLabel>
	{#each board.statuses as s (s.id)}
		<MenuItem
			disabled={s.id === task.status_id}
			onselect={() => board.moveTo(task, s.id, 'bottom')}
		>
			<span class="flex items-center gap-2">
				<StatusDot category={s.category} color={s.color} label={s.name} />
				{s.name}
			</span>
		</MenuItem>
	{/each}
	{#if task.parent_id === null}
		<MenuSeparator />
		<MenuItem icon={ArrowUpToLine} onselect={() => board.moveTo(task, task.status_id, 'top')}>
			{m('board.menu.top')}
		</MenuItem>
		<MenuItem icon={ArrowDownToLine} onselect={() => board.moveTo(task, task.status_id, 'bottom')}>
			{m('board.menu.bottom')}
		</MenuItem>
	{/if}
	{#if !viewport.isTouch}
		<MenuSeparator />
		<MenuItem icon={Move} shortcut="Space" onselect={() => board.pickUp(task)}>
			{m('board.menu.pickUp')}
		</MenuItem>
	{/if}
</Menu>
