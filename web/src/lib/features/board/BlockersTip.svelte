<script lang="ts">
	/** The content of the tooltip on a card's "waiting" marker: the decisions and tasks it waits for. */
	import { isRestricted, type TaskLink } from '$lib/api';
	import { waitText } from '$lib/features/decisions/need';
	import { t } from '$lib/i18n/index.svelte';
	import { openBlockers } from './blockers';
	import { m } from './messages';
	import type { Waiting } from './model';

	let {
		waiting,
		inherited = false
	}: {
		waiting: Waiting;
		/** It is the task of the subtask on the card that waits: say so. */
		inherited?: boolean;
	} = $props();

	const task = $derived(waiting.task);
	let all = $state<TaskLink[] | null>(null);
	/** Only what holds up this card: a subtask does not wait for its siblings. */
	const list = $derived(all && all.filter((b) => waiting.blockers.includes(b.id)));
	let failed = $state(false);

	$effect(() => {
		let alive = true;
		openBlockers(task).then(
			(l) => alive && (all = l),
			() => alive && (failed = true)
		);
		return () => {
			alive = false;
		};
	});
</script>

<div class="flex max-w-64 flex-col gap-1 py-0.5 text-left">
	{#each waiting.decisions as d (d.id)}
		<span class="font-normal">{waitText(d)}</span>
	{/each}
	{#if waiting.blockers.length === 0}
		{#if inherited}
			<span class="font-normal opacity-70">{m('board.card.taskWaits', { title: task.title })}</span>
		{/if}
	{:else if list && list.length > 0}
		<span class="text-[0.6875rem] font-semibold tracking-wide uppercase opacity-70">
			{inherited ? m('board.card.taskWaitsFor', { title: task.title }) : m('board.card.waitsFor')}
		</span>
		{#each list as b (b.id)}
			<span class="flex items-baseline gap-1.5">
				<span class="shrink-0 font-mono text-[0.6875rem] tabular opacity-80">{b.ref}</span>
				<span class="line-clamp-2 font-normal">
					{isRestricted(b) ? t('task.restricted') : b.title}
				</span>
			</span>
		{/each}
	{:else}
		<span>{m('board.card.blockedBy', { count: waiting.blockers.length })}</span>
		{#if !list && !failed}
			<span class="h-3 w-40 animate-pulse rounded bg-current opacity-20"></span>
		{/if}
	{/if}
</div>
