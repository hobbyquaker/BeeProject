<script lang="ts">
	/**
	 * The subtasks on their task's card: tick them off, change their status, open them. The card
	 * stays one tab stop; Tab goes on into this list, the arrow keys move inside it.
	 */
	import { isOver, notNeededText, waitText } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { ChevronDown, Handshake, Hourglass } from '@lucide/svelte';
	import type { TaskSummary } from '$lib/api';
	import { Assignees } from '$lib/components/ui';
	import { providerShort, providerText } from '$lib/features/contractors/provider';
	import { statusOf } from '$lib/stores/allProjects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { sameAssignees } from '$lib/utils/assignees';
	import { checklistText } from '../task/checklist';
	import ChecklistProgress from '../task/ChecklistProgress.svelte';
	import StatusChip from '../task/StatusChip.svelte';
	import StatusTick from '../task/StatusTick.svelte';
	import { getBoard } from './context';
	import { m } from './messages';
	import { pickRows } from './model';

	let { task }: { task: TaskSummary } = $props();

	const board = getBoard();
	const all = $derived(board.subtasksOf(task.id));
	const canEdit = $derived(board.canEditCard(task));
	const picked = $derived(
		pickRows(all, {
			expanded: board.lists.expanded.has(task.id),
			keep: board.lists.keep,
			matches: board.matchesText,
			parentDone: task.status_category === 'done',
			onlyMatches: board.view === 'hidden'
		})
	);
	const more = $derived(picked.hidden > 0 || picked.canCollapse);

	let list = $state<HTMLElement>();
	/** The row Tab leads to: the last one that had the focus. */
	let at = $state<number | 'more' | null>(null);
	const stop = $derived(
		at === 'more' && more
			? 'more'
			: (picked.rows.find((r) => r.id === at)?.id ?? picked.rows[0]?.id ?? 'more')
	);
	const tab = (id: number | 'more') => (board.tabStop === task.id && stop === id ? 0 : -1);

	function onkeydown(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey || !list) return;
		const target = e.target as HTMLElement;
		const row = target.closest<HTMLElement>('[data-row]');
		if (!row) return;
		const stops = [...list.querySelectorAll<HTMLElement>('[data-stop]')];
		const here = stops.findIndex((x) => row.contains(x));
		const sub = all.find((x) => x.id === Number(row.dataset.row));
		switch (e.key) {
			case 'ArrowUp':
				if (here > 0) stops[here - 1].focus();
				else board.focusCard(task.id);
				break;
			case 'ArrowDown':
				if (here < stops.length - 1) stops[here + 1].focus();
				break;
			case 'Home':
				stops[0].focus();
				break;
			case 'End':
				stops[stops.length - 1].focus();
				break;
			case 'ArrowLeft':
			case 'Escape':
				board.focusCard(task.id);
				break;
			case ' ':
				if (!sub || target.closest('button')) return;
				if (canEdit) board.tick(sub);
				break;
			case 's':
			case 'S':
				if (!sub || !canEdit) return;
				board.subtaskMenu = sub.id;
				break;
			default:
				return;
		}
		e.preventDefault();
		e.stopPropagation();
	}
</script>

{#if picked.rows.length > 0 || more}
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div class="border-t border-line/70 px-1.5 py-1" {onkeydown} bind:this={list}>
		<ul aria-label={m('board.rows.label', { ref: task.ref })}>
			{#each picked.rows as sub (sub.id)}
				{const done = $derived(isOver(sub))}
				{const status = $derived(statusOf(sub.status_id)?.name ?? '')}
				{const provider = $derived(done ? null : sub.commissioned)}
				<li
					data-row={sub.id}
					class="group/row relative flex min-h-7 items-start gap-1.5 rounded-md py-1 pr-1.5 pl-[3px] transition-colors hover:bg-hover touch:min-h-10 touch:items-center"
				>
					<span data-no-drag class="flex h-5 shrink-0 items-center">
						<StatusTick
							task={sub}
							{canEdit}
							size={15}
							tabindex={-1}
							onclick={() => board.tick(sub)}
						/>
					</span>
					<a
						data-stop
						href={taskPanel.href(sub.ref)}
						draggable="false"
						tabindex={tab(sub.id)}
						aria-label={[
							sub.ref,
							sub.title,
							status,
							checklistText(sub),
							sub.not_needed && notNeededText(sub.not_needed),
							...sub.waiting_decisions.map(waitText),
							provider && providerText(provider)
						]
							.filter(Boolean)
							.join(', ')}
						aria-describedby="bee-board-rows-help"
						class="min-w-0 flex-1 text-[0.8125rem] leading-5 break-words outline-none select-none [-webkit-touch-callout:none] after:absolute after:inset-0 after:rounded-md focus-visible:outline-none focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring {done
							? 'text-subtle line-through decoration-line-strong'
							: 'text-fg'}"
						onclick={(e) => board.open(sub, e)}
						onfocus={() => {
							at = sub.id;
							board.focused(task);
						}}
					>
						<span class="line-clamp-2">{sub.title}</span>
						{#if sub.checklist_count > 0}
							<!-- A block, not flex: so the line through a finished title stops before it. -->
							<span class="block text-xs leading-4">
								<ChecklistProgress task={sub} tips={false} muted={!done} />
							</span>
						{/if}
						{#if provider}
							<!-- Somebody booked does this one. -->
							<span class="flex items-center gap-1 text-xs leading-4 text-muted">
								<Handshake size={12} class="shrink-0" aria-hidden="true" />
								<span class="truncate">{providerShort(provider)}</span>
							</span>
						{/if}
					</a>
					{#if sub.not_needed}
						<NotNeeded reason={sub.not_needed} class="relative z-1" />
					{:else if sub.blocked && !done}
						<span
							class="flex h-5 shrink-0 items-center text-danger-text"
							title={sub.waiting_decisions.length
								? sub.waiting_decisions.map(waitText).join(', ')
								: m('board.card.blocked')}
						>
							<Hourglass size={11} strokeWidth={2.4} aria-hidden="true" />
						</span>
					{/if}
					<!-- Where there is no word, the arrow lies over the end of the title instead of taking
					     width from every row; on a touch screen it is always there and has its place. -->
					<span
						data-no-drag
						class="flex h-5 shrink-0 items-center {sub.status_category === 'active' || !canEdit
							? ''
							: 'absolute top-1 right-1 rounded-full group-focus-within/row:bg-hover group-hover/row:bg-hover touch:relative touch:top-0 touch:right-0'}"
					>
						<StatusChip
							task={sub}
							{canEdit}
							compact
							tabindex={-1}
							bind:open={
								() => board.subtaskMenu === sub.id,
								(open) => {
									if (open) board.subtaskMenu = sub.id;
									else if (board.subtaskMenu === sub.id) board.subtaskMenu = null;
								}
							}
							onchange={(s) => board.setStatus(sub, s)}
						/>
					</span>
					{#if !sameAssignees(sub, task)}
						<Assignees users={sub.assignees} size="xs" class="shrink-0" />
					{/if}
				</li>
			{/each}
		</ul>
		{#if more}
			<div data-row="more" data-no-drag>
				<button
					type="button"
					data-stop
					tabindex={tab('more')}
					aria-expanded={picked.canCollapse}
					class="flex h-6 w-full items-center gap-1.5 rounded-md pr-1.5 pl-[3px] text-xs font-medium text-subtle transition-colors hover:bg-hover hover:text-fg touch:h-10"
					onfocus={() => {
						at = 'more';
						board.focused(task);
					}}
					onclick={() => {
						const { expanded } = board.lists;
						if (!expanded.delete(task.id)) expanded.add(task.id);
					}}
				>
					<span class="flex w-5 shrink-0 justify-center">
						<ChevronDown
							size={13}
							class="transition-transform {picked.canCollapse ? 'rotate-180' : ''}"
							aria-hidden="true"
						/>
					</span>
					{picked.canCollapse
						? m('board.rows.less')
						: m(picked.hiddenOpen > 0 ? 'board.rows.more' : 'board.rows.moreDone', {
								count: picked.hidden
							})}
				</button>
			</div>
		{/if}
	</div>
{/if}
