<script lang="ts">
	/**
	 * The subtasks on a card of the phone's board, for the thumb: tick, open, change the status. A
	 * room with eight of them would fill the screen, so it starts with what is under way or next and
	 * unfolds in place. The desktop board's list is `board/SubtaskList.svelte`.
	 */
	import { isOver, notNeededText, waitText } from '$lib/features/decisions/need';
	import NotNeeded from '$lib/features/decisions/NotNeeded.svelte';
	import { ChevronDown, Handshake, Hourglass } from '@lucide/svelte';
	import { prefersReducedMotion } from 'svelte/motion';
	import { slide } from 'svelte/transition';
	import type { Id, Status, TaskSummary } from '$lib/api';
	import { Assignees } from '$lib/components/ui';
	import { m } from '$lib/features/board/messages';
	import { pickRows } from '$lib/features/board/model';
	import { providerShort, providerText } from '$lib/features/contractors/provider';
	import StatusChip from '$lib/features/task/StatusChip.svelte';
	import StatusTick from '$lib/features/task/StatusTick.svelte';
	import { statusOf } from '$lib/stores/allProjects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { sameAssignees } from '$lib/utils/assignees';

	interface Props {
		task: TaskSummary;
		subtasks: readonly TaskSummary[];
		canEdit: boolean;
		/** Which cards are unfolded, and which rows were ticked off here. */
		lists: { expanded: Set<Id>; keep: ReadonlySet<Id> };
		ontick: (sub: TaskSummary) => void;
		onstatus: (sub: TaskSummary, status: Status) => void;
	}
	let { task, subtasks, canEdit, lists, ontick, onstatus }: Props = $props();

	const ROWS = 2;
	const picked = $derived(
		pickRows(subtasks, {
			rows: ROWS,
			activeFirst: true,
			expanded: lists.expanded.has(task.id),
			keep: lists.keep,
			matches: () => false,
			parentDone: task.status_category === 'done',
			onlyMatches: false
		})
	);
	const duration = $derived(prefersReducedMotion.current ? 0 : 170);
</script>

<div class="border-t border-line/70 py-0.5">
	<ul aria-label={m('board.rows.label', { ref: task.ref })}>
		{#each picked.rows as sub (sub.id)}
			{const done = $derived(isOver(sub))}
			{const status = $derived(statusOf(sub.status_id)?.name ?? '')}
			{const provider = $derived(done ? null : sub.commissioned)}
			<li
				data-row={sub.ref}
				class="group/row relative flex min-h-11 items-center gap-3 pr-[1.125rem] pl-4 active:bg-hover"
				transition:slide={{ duration }}
			>
				<StatusTick task={sub} {canEdit} size={19} onclick={() => ontick(sub)} />
				<a
					href={taskPanel.href(sub.ref)}
					aria-label={[
						sub.ref,
						sub.title,
						status,
						sub.not_needed && notNeededText(sub.not_needed),
						...sub.waiting_decisions.map(waitText),
						provider && providerText(provider)
					]
						.filter(Boolean)
						.join(', ')}
					class="min-w-0 flex-1 py-2 text-[0.9375rem] leading-snug [overflow-wrap:anywhere] outline-none [-webkit-touch-callout:none] after:absolute after:inset-0 focus-visible:after:outline-2 focus-visible:after:-outline-offset-2 focus-visible:after:outline-ring {done
						? 'text-subtle line-through decoration-line-strong'
						: 'text-fg'}"
				>
					<span class="line-clamp-2">{sub.title}</span>
					{#if provider}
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
						class="shrink-0 text-danger-text"
						title={sub.waiting_decisions.length
							? sub.waiting_decisions.map(waitText).join(', ')
							: m('board.card.blocked')}
					>
						<Hourglass size={13} strokeWidth={2.4} aria-hidden="true" />
					</span>
				{/if}
				{#if !sameAssignees(sub, task)}
					<Assignees users={sub.assignees} size="xs" class="shrink-0" />
				{/if}
				<StatusChip task={sub} {canEdit} compact onchange={(s) => onstatus(sub, s)} />
			</li>
		{/each}
	</ul>
	{#if picked.hidden > 0 || picked.canCollapse}
		<button
			type="button"
			aria-expanded={picked.canCollapse}
			class="flex h-11 w-full items-center gap-3 pl-4 text-sm font-medium text-muted active:bg-hover"
			onclick={() => {
				if (!lists.expanded.delete(task.id)) lists.expanded.add(task.id);
			}}
		>
			<span class="flex w-5 shrink-0 justify-center">
				<ChevronDown
					size={18}
					class="transition-transform duration-200 {picked.canCollapse ? 'rotate-180' : ''}"
					aria-hidden="true"
				/>
			</span>
			{picked.canCollapse
				? m('board.rows.less')
				: m(picked.hiddenOpen > 0 ? 'board.rows.more' : 'board.rows.moreDone', {
						count: picked.hidden
					})}
		</button>
	{/if}
</div>
