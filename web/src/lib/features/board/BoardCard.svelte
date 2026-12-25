<script lang="ts">
	/**
	 * A card on the board: a link that opens the task (so it can also be opened in a new tab),
	 * the handle for dragging, and a small button for the move menu. Below the link the list of the
	 * subtasks. With cards of their own (`own`) the subtasks of one task share a colour.
	 */
	import { Ellipsis } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { ProjectMark } from '$lib/components/ui';
	import { providerText } from '$lib/features/contractors/provider';
	import { formatDate, t } from '$lib/i18n/index.svelte';
	import { projectOf } from '$lib/stores/allProjects.svelte';
	import { checklistText } from '$lib/features/task/checklist';
	import { repeatMark } from '$lib/features/task/repeat';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { nameList } from '$lib/utils/assignees';
	import { projectColor } from '$lib/utils/projectColor';
	import { notNeededText, waitText } from '$lib/features/decisions/need';
	import CardFace from './CardFace.svelte';
	import CardMenu from './CardMenu.svelte';
	import { getBoard } from './context';
	import { m } from './messages';
	import { waitingFor } from './model';
	import SubtaskList from './SubtaskList.svelte';

	let { task, source = false }: { task: TaskSummary; source?: boolean } = $props();

	const board = getBoard();
	const canEdit = $derived(board.canEditCard(task));
	/**
	 * On the board over all projects every card says which one it is from (D-44). Colour means the project
	 * there and nothing else, so the subtasks of one task have no colour of their own.
	 */
	const project = $derived(board.all ? projectOf(task.project_id) : undefined);
	const menuOpen = $derived(board.menuFor === task.id);
	const parent = $derived(board.parentOf(task));
	const isSubtask = $derived(task.parent_id !== null);
	/** With cards of their own: the task this one belongs to, whose subtasks are a family. */
	const family = $derived(board.view === 'own' ? task.parent_id : null);
	const waiting = $derived(waitingFor(task, parent, tasks));
	const lit = $derived(family !== null && board.family === family);

	/** Everything a card says, in one sentence for screen readers. */
	const label = $derived(
		[
			task.ref,
			task.title,
			project?.name,
			parent ? m('board.card.subtaskOf', { task: `${parent.ref} ${parent.title}` }) : null,
			t(`priority.${task.priority}`),
			task.status_category === 'done' ? m('board.card.done') : null,
			task.not_needed ? notNeededText(task.not_needed) : null,
			...(waiting?.decisions.map(waitText) ?? []),
			waiting?.blockers.length
				? m('board.card.blockedBy', { count: waiting.blockers.length })
				: null,
			task.due_date ? m('board.card.due', { date: formatDate(task.due_date, 'long') }) : null,
			task.repeat ? repeatMark(task.repeat) : null,
			task.subtask_count
				? m('board.card.subtasks', { done: task.subtask_done_count, count: task.subtask_count })
				: null,
			checklistText(task),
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
	/**
	 * A small card has its people at the right edge, right below the ref: the menu button is as flat as
	 * the row of the ref, so it covers neither them nor the title. For a finger it is larger and stands
	 * beside them (up to three and "+2": 1.25rem, and 0.875rem for each that overlaps it).
	 */
	const beside = $derived(isSubtask ? Math.min(task.assignees.length, 4) : 0);
</script>

<div
	role="listitem"
	data-card-id={task.id}
	data-flip="c{task.id}"
	data-drag-source={source ? '' : undefined}
	data-parent-id={task.parent_id ?? undefined}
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
		data-project-color={project ? projectColor(project) : undefined}
		style={family === null
			? undefined
			: `--family: ${project ? 'var(--project)' : board.accent(family)}`}
	>
		{#if project}
			<ProjectMark {project} as="tab" />
		{:else if family !== null}
			<span class="absolute inset-y-0 left-0 w-[3px] bg-[var(--family)]" aria-hidden="true"></span>
		{/if}
		<a
			href={taskPanel.href(task.ref)}
			draggable="false"
			tabindex={board.tabStop === task.id ? 0 : -1}
			aria-label={label}
			aria-describedby="bee-board-kbd-help"
			class="block rounded-xl px-3 -outline-offset-2 select-none {isSubtask
				? 'pt-1.5 pb-2'
				: 'pt-2.5 pb-3'} [-webkit-touch-callout:none] {canEdit ? 'cursor-grab' : ''}"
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
			<div class={task.not_needed ? 'opacity-70' : ''}><CardFace {task} {parent} /></div>
		</a>
		{#if board.view !== 'own' && !isSubtask}
			<SubtaskList {task} />
		{/if}
		{#if canEdit}
			<div
				data-no-drag
				class="absolute transition-opacity duration-100 touch:top-0.5 {isSubtask
					? 'top-px'
					: 'top-1.5'} right-1.5 {beside
					? 'touch:right-[var(--beside)]'
					: 'touch:right-0.5'} {menuOpen
					? ''
					: 'opacity-0 group-focus-within/card:opacity-100 group-hover/card:opacity-100 touch:opacity-100'}"
				style:--beside={beside ? `${1.375 + 0.875 * beside}rem` : undefined}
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
						class="flex w-7 {isSubtask
							? 'h-5'
							: 'h-7'} items-center justify-center rounded-md bg-surface text-muted transition-colors hover:bg-hover hover:text-fg touch:size-8 touch:bg-transparent"
						onclick={() => (board.menuFor = task.id)}
					>
						<Ellipsis size={15} aria-hidden="true" />
					</button>
				{/if}
			</div>
		{/if}
	</article>
</div>
