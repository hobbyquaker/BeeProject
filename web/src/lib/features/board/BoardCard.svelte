<script lang="ts">
	/**
	 * A card on the board: a link that opens the task (so it can also be opened in a new tab),
	 * the handle for dragging, and a small button for the move menu. Below the link the list of the
	 * subtasks. A subtask with a card of its own (`own cards`) shares a colour with its task.
	 */
	import { Ellipsis } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { providerText } from '$lib/features/contractors/provider';
	import { formatDate, t } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { nameList } from '$lib/utils/assignees';
	import CardFace from './CardFace.svelte';
	import CardMenu from './CardMenu.svelte';
	import { getBoard } from './context';
	import { m } from './messages';
	import SubtaskList from './SubtaskList.svelte';

	let { task, source = false }: { task: TaskSummary; source?: boolean } = $props();

	const board = getBoard();
	const menuOpen = $derived(board.menuFor === task.id);
	const parent = $derived(board.parentOf(task));
	const isSubtask = $derived(task.parent_id !== null);
	/** With cards of their own: the task of this card's family, if it has one. */
	const family = $derived(
		board.view === 'own' && (isSubtask || task.subtask_count > 0)
			? (task.parent_id ?? task.id)
			: null
	);
	const lit = $derived(family !== null && board.family === family);

	/** Everything a card says, in one sentence for screen readers. */
	const label = $derived(
		[
			task.ref,
			task.title,
			parent ? m('board.card.subtaskOf', { task: `${parent.ref} ${parent.title}` }) : null,
			t(`priority.${task.priority}`),
			task.status_category === 'done' ? m('board.card.done') : null,
			task.blocked && task.status_category !== 'done'
				? m('board.card.blockedBy', { count: Math.max(1, task.blocked_by_count) })
				: null,
			task.due_date ? m('board.card.due', { date: formatDate(task.due_date, 'long') }) : null,
			task.subtask_count
				? m('board.card.subtasks', { done: task.subtask_done_count, count: task.subtask_count })
				: null,
			task.open_decision_count
				? m('board.card.decisions', { count: task.open_decision_count })
				: null,
			task.shopping_open_count
				? m('board.card.shopping', { count: task.shopping_open_count })
				: null,
			task.commission_open_count
				? m('board.card.commissions', { count: task.commission_open_count })
				: null,
			task.commissioned && task.status_category !== 'done' ? providerText(task.commissioned) : null,
			task.assignees.length
				? m('board.card.assignee', { name: nameList(task.assignees.map((u) => u.name)) })
				: null
		]
			.filter(Boolean)
			.join(', ')
	);
	/** A small card has its people at the right edge, up to three and "+2": the menu goes beside them. */
	const beside = $derived(isSubtask ? Math.min(task.assignees.length, 4) : 0);
</script>

<div
	role="listitem"
	data-card-id={task.id}
	data-flip="c{task.id}"
	data-drag-source={source ? '' : undefined}
	data-parent-id={task.parent_id ?? undefined}
	data-loose={board.loose.has(task.id) ? '' : undefined}
	class={source
		? 'pointer-events-none h-0 overflow-hidden opacity-0'
		: isSubtask
			? 'pb-1.5'
			: 'pb-2'}
	onpointerdown={(e) => board.drag.onpointerdown(e, task.id)}
	onpointerenter={(e) => {
		if (family !== null && e.pointerType !== 'touch') board.pointAt(family);
	}}
	onpointerleave={() => {
		if (family !== null) board.pointAt(null);
	}}
>
	<article
		data-card
		class="bee-card group/card relative overflow-clip rounded-xl border bg-surface shadow-xs transition-[border-color,box-shadow,background-color] duration-150 hover:shadow-sm {lit
			? 'border-[color-mix(in_oklab,var(--family)_65%,var(--line))] !bg-[color-mix(in_oklab,var(--family)_7%,var(--surface))]'
			: 'border-line hover:border-line-strong'}"
		style={family === null ? undefined : `--family: ${board.accent(family)}`}
	>
		{#if family !== null}
			<span
				class="absolute inset-y-0 left-0 bg-[var(--family)] {isSubtask ? 'w-[3px]' : 'w-[5px]'}"
				aria-hidden="true"
			></span>
		{/if}
		<a
			href={taskPanel.href(task.ref)}
			draggable="false"
			tabindex={board.tabStop === task.id ? 0 : -1}
			aria-label={label}
			aria-describedby="bee-board-kbd-help"
			class="block rounded-xl px-3 -outline-offset-2 select-none {isSubtask
				? 'pt-1.5 pb-2'
				: 'pt-2.5 pb-3'} [-webkit-touch-callout:none] {board.canEdit ? 'cursor-grab' : ''}"
			onclick={(e) => board.open(task, e)}
			onkeydown={(e) => board.keydown(e, task)}
			onfocus={() => {
				board.focused(task);
				board.focusIn(family);
			}}
			onblur={() => {
				board.focusIn(null);
				if (board.drag.moving?.mode === 'keyboard' && board.drag.moving.id === task.id)
					void board.drag.cancel();
			}}
		>
			<CardFace {task} {parent} />
		</a>
		{#if board.view !== 'own' && !isSubtask}
			<SubtaskList {task} />
		{/if}
		{#if board.canEdit}
			<div
				data-no-drag
				class="absolute transition-opacity duration-100 touch:top-0.5 {isSubtask
					? 'top-1'
					: 'top-1.5'} {beside ? '' : 'right-1.5 touch:right-0.5'} {menuOpen
					? ''
					: 'opacity-0 group-focus-within/card:opacity-100 group-hover/card:opacity-100 touch:opacity-100'}"
				style:right={beside ? `${1.375 + 0.875 * beside}rem` : undefined}
			>
				{#if menuOpen}
					<CardMenu
						{task}
						onclose={() => {
							if (board.menuFor === task.id) board.menuFor = null;
						}}
					/>
				{:else}
					<button
						type="button"
						tabindex="-1"
						aria-label={m('board.card.menu', { ref: task.ref })}
						aria-haspopup="menu"
						class="flex size-7 items-center justify-center rounded-md bg-surface text-muted transition-colors hover:bg-hover hover:text-fg touch:size-8 touch:bg-transparent"
						onclick={() => (board.menuFor = task.id)}
					>
						<Ellipsis size={15} aria-hidden="true" />
					</button>
				{/if}
			</div>
		{/if}
	</article>
</div>
