<script lang="ts">
	/** One status as a column: its name and count, the quick-add, and the cards. */
	import type { Status, TaskSummary } from '$lib/api';
	import { Button, Spinner, StatusDot, Tooltip } from '$lib/components/ui';
	import BoardCard from './BoardCard.svelte';
	import CardFace from './CardFace.svelte';
	import { getBoard } from './context';
	import { m } from './messages';
	import { renderItems, type MovingCard } from './model';
	import QuickAdd from './QuickAdd.svelte';

	interface Props {
		status: Status;
		/** The cards that pass the filters, in order. */
		cards: readonly TaskSummary[];
		/** How many cards the column has without filters. */
		total: number;
		/** So many more pass the filters and are not shown yet. */
		more?: number;
		onmore?: () => void;
		/** The card being moved (it may come from another column), and where to. */
		moved: MovingCard | null;
	}
	let { status, cards, total, more = 0, onmore, moved }: Props = $props();

	const board = getBoard();
	const moving = $derived(board.drag.moving);
	const items = $derived(renderItems(cards, moved, status.id));
	const pending = $derived(board.pending.filter((p) => p.statusId === status.id));
	/**
	 * What is being created stands where it will be: a task below the one before it, or at the
	 * top; a subtask below its siblings.
	 */
	const pendingAfter = $derived.by(() => {
		const p = pending[0];
		if (!p) return -1;
		return items.findLastIndex(
			(i) =>
				i.kind === 'card' &&
				(p.parentId === null
					? i.task.id === p.run.last
					: i.task.parent_id === p.parentId || i.task.id === p.parentId)
		);
	});
	const target = $derived(moving?.statusId === status.id);
	/** A subtask is carried over this column: a drop gives it this status, wherever it is. */
	const setsStatus = $derived(target && moved?.slot === false);
	/** What the card over this column would get, by its own project's name. */
	const lands = $derived(setsStatus && moved ? board.landing(moved.task, status) : undefined);
	const shown = $derived(cards.length + more);
	/** Cards of subtasks among them. */
	const subtasks = $derived(cards.reduce((n, x) => n + (x.parent_id === null ? 0 : 1), 0));
	const empty = $derived(items.length === 0 && pending.length === 0);

	let body = $state<HTMLElement>();
	const adding = $derived(board.addingIn === status.id && !board.addingTo);
	$effect(() => {
		if (adding && body) body.scrollTop = 0;
	});
	// While tasks are being written into the quick-add, keep the newest one in view.
	$effect(() => {
		const newest = pending.at(-1);
		if (!newest || !body) return;
		const el = body.querySelector<HTMLElement>(`[data-pending="${newest.key}"]`);
		if (!el) return;
		const end = el.offsetTop + el.offsetHeight;
		if (end > body.scrollTop + body.clientHeight) body.scrollTop = end - body.clientHeight;
		else if (el.offsetTop < body.scrollTop) body.scrollTop = el.offsetTop;
	});
</script>

{#snippet pendingCards()}
	{#each pending as p (p.key)}
		<div class="pb-2" aria-busy="true" data-pending={p.key}>
			<div
				class="flex items-start gap-2 rounded-xl border border-dashed border-line-strong bg-surface/60 px-3 py-2.5"
			>
				<p class="line-clamp-3 min-w-0 flex-1 text-sm leading-5 font-medium text-muted">
					{p.title}
				</p>
				<Spinner size={14} class="mt-0.5 shrink-0 text-subtle" />
			</div>
		</div>
	{/each}
{/snippet}

<section
	data-column-id={status.id}
	aria-label={status.name}
	class="relative flex max-h-full w-[18.5rem] shrink-0 snap-center flex-col rounded-2xl bg-sunken transition-shadow duration-150 phone:w-[calc(100vw-3.5rem)] {target
		? 'ring-2 ring-accent/45 ring-inset'
		: 'ring-1 ring-line/60 ring-inset'}"
>
	<header class="flex h-11 shrink-0 items-center gap-2 pr-3 pl-3.5">
		<StatusDot category={status.category} color={status.color} label="" />
		<h2 class="min-w-0 truncate text-[0.8125rem] font-semibold text-fg">{status.name}</h2>
		<Tooltip
			text={shown === total && (more > 0 || board.all)
				? m('board.countCards', { count: total })
				: shown === total
					? m('board.column.count', { count: total - subtasks }) +
						(subtasks ? ` · ${m('board.countSubtasks', { count: subtasks })}` : '')
					: m('board.column.countOf', { shown, count: total })}
		>
			<span class="text-xs font-medium text-subtle tabular">
				{#if shown === total}{total}{:else}{shown}<span class="opacity-60">/{total}</span>{/if}
			</span>
		</Tooltip>
	</header>

	{#if board.canEdit}<QuickAdd {status} />{/if}

	<div
		bind:this={body}
		data-column-body
		role={empty ? undefined : 'list'}
		aria-label={empty ? undefined : status.name}
		class="bee-column-body relative flex min-h-16 flex-1 flex-col overflow-x-hidden overflow-y-auto overscroll-y-contain rounded-b-2xl px-2 pt-0.5"
	>
		{#if pendingAfter < 0}{@render pendingCards()}{/if}
		{#each items as item, i (item.key)}
			{#if item.kind === 'card'}
				<BoardCard task={item.task} source={item.source} />
			{:else if moving}
				<div
					class="shrink-0 {item.task.parent_id !== null ? 'pb-1.5' : 'pb-2'}"
					style="height: {moving.height}px"
					data-flip={moving.mode === 'keyboard' ? 'slot' : undefined}
				>
					{#if moving.mode === 'keyboard'}
						<div
							data-slot
							aria-hidden="true"
							class="h-full overflow-clip rounded-xl border border-accent bg-surface px-3 shadow-md ring-2 ring-accent/50 {item
								.task.parent_id !== null
								? 'pt-1.5 pb-2'
								: 'pt-2.5 pb-3'}"
						>
							<CardFace task={item.task} parent={board.parentOf(item.task)} tips={false} />
						</div>
					{:else}
						<div
							data-slot
							class="h-full animate-fade-in rounded-xl border-2 border-dashed border-accent/45 bg-accent-soft/50"
						></div>
					{/if}
				</div>
			{/if}
			{#if i === pendingAfter}{@render pendingCards()}{/if}
		{/each}
		{#if more > 0}
			<Button variant="ghost" size="sm" block class="mb-2 shrink-0" onclick={onmore}>
				{m('board.column.more', { count: more })}
			</Button>
		{/if}
		{#if empty}
			<p
				class="flex flex-1 items-center justify-center px-3 pb-2 text-center text-xs text-subtle select-none"
			>
				{board.filtering && total > 0 ? m('board.column.emptyFiltered') : m('board.column.empty')}
			</p>
		{/if}
	</div>

	{#if setsStatus}
		<div
			class="pointer-events-none absolute inset-0 z-10 flex animate-fade-in items-start justify-center rounded-2xl border-2 border-dashed border-accent bg-accent/10 px-3 pt-3 phone:justify-start"
			aria-hidden="true"
		>
			<span
				class="flex max-w-full items-center gap-2 rounded-full border border-line bg-raised px-3.5 py-2 text-[0.8125rem] font-semibold text-fg shadow-md"
			>
				{#if lands}
					<StatusDot category={lands.category} color={lands.color} label="" />
					<span class="truncate">{m('board.drop.status', { status: lands.name })}</span>
				{:else}
					<span class="truncate">{m('board.drop.none')}</span>
				{/if}
			</span>
		</div>
	{/if}
</section>
