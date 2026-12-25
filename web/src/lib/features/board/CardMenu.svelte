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
		ListPlus,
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
	import { followsSubtasks } from '../task/status';
	import { getBoard } from './context';
	import { m } from './messages';

	let { task, onclose }: { task: TaskSummary; onclose: () => void } = $props();

	const board = getBoard();
	const parent = $derived(board.parentOf(task));
	/** Whose steps the graph can show from here. */
	const ordered = $derived(task.subtask_count > 0 ? task : parent);
	const follows = $derived(followsSubtasks(task));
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
			class="bg-surface {task.parent_id !== null ? 'not-touch:!h-5' : ''}"
		/>
	{/snippet}
	<MenuItem icon={PanelRightOpen} onselect={() => board.open(task)}>
		{m('board.menu.open')}
	</MenuItem>
	{#if parent}
		<!-- The task has no card here: what its card would offer. -->
		<MenuSeparator />
		<MenuLabel>
			<span class="line-clamp-2">
				{m('board.menu.parent', {
					title: parent.title,
					done: parent.subtask_done_count,
					count: parent.subtask_count
				})}
			</span>
		</MenuLabel>
		<MenuItem icon={CornerLeftUp} onselect={() => board.open(parent)}>
			{m('board.menu.openParent')}
		</MenuItem>
	{/if}
	{#if board.view === 'own'}
		<MenuItem icon={ListPlus} onselect={() => board.addSubtask(task)}>
			{m(parent ? 'board.menu.addSibling' : 'board.menu.addSubtask')}
		</MenuItem>
	{/if}
	{#if ordered}
		<MenuItem icon={GitFork} onselect={() => void goto(graphHref(ordered.ref))}>
			{m('board.menu.graph')}
		</MenuItem>
	{/if}
	<MenuSeparator />
	{#if follows}
		<MenuLabel>{m('board.statusFollows')}</MenuLabel>
	{:else}
		<MenuLabel>{m(parent ? 'board.menu.setStatus' : 'board.menu.moveTo')}</MenuLabel>
		{#each board.statusesOf(task) as s (s.id)}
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
	{/if}
	{#if task.parent_id === null && !board.all}
		{#if !follows}<MenuSeparator />{/if}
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
