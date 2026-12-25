<script lang="ts">
	/**
	 * A decision in the graph, or one of its options. The decision is a pointed shape with the
	 * question and leads to it on its task; an option is a pill, and choosing it is one click (and a
	 * question back) away.
	 */
	import { Check, CircleHelp, Lock } from '@lucide/svelte';
	import { isRestricted } from '$lib/api';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { DECISION_H, DECISION_W, OPTION_H, OPTION_W, type ForkNode } from './decisions';
	import { t } from './messages';

	interface Props {
		id: number;
		node: ForkNode;
		x: number;
		y: number;
		compact: boolean;
		mark: 'none' | 'focus' | 'chain' | 'dim';
		canEdit: boolean;
		/** A task's name, for what an option leads to. */
		nameOf: (id: number) => string;
		onchoose: () => void;
	}
	let { id, node, x, y, compact, mark, canEdit, nameOf, onchoose }: Props = $props();

	const d = $derived(node.decision);
	const hidden = $derived(isRestricted(d.task));
	const question = $derived(d.question ?? t('graph.decision.elsewhere', { ref: d.task.ref }));
	const decided = $derived(d.state === 'decided');
	/** Nobody has to take it any more. */
	const moot = $derived(!decided && !isRestricted(d.task) && d.task.not_needed !== null);
	const href = $derived(taskPanel.href(d.task.ref, 'decisions'));
	const place = $derived(`transform:translate(${x}px,${y}px);`);
	const base =
		'absolute top-0 left-0 text-left outline-none select-none transition-[opacity,transform,background-color,border-color,color] duration-500 ease-out motion-reduce:transition-none ';

	const optionText = (o: { title: string | null; chosen: boolean; task_ids: number[] }) =>
		[
			t(decided ? (o.chosen ? 'graph.option.chosen' : 'graph.option.lost') : 'graph.option.open', {
				title: o.title ?? '…'
			}),
			o.task_ids.map(nameOf).filter(Boolean).join(', ') || t('graph.option.nothing')
		].join(': ');
	/** The whole fork in words: the lines are only a picture. */
	const label = $derived(
		[
			`${t(decided ? 'graph.decision.decided' : 'graph.decision.open')}: ${question}`,
			...(d.task_ids.length
				? [`${t('graph.decision.whole')}: ${d.task_ids.map(nameOf).filter(Boolean).join(', ')}`]
				: []),
			...d.options.map(optionText)
		].join('. ')
	);
	const W = DECISION_W;
	const H = DECISION_H;
	const TIP = 22;
</script>

{#if node.kind === 'decision'}
	{#snippet body()}
		<svg class="absolute inset-0 overflow-visible" width={W} height={H} aria-hidden="true">
			<path
				d="M{TIP},1 H{W - TIP} L{W - 1},{H / 2} L{W - TIP},{H - 1} H{TIP} L1,{H / 2} Z"
				stroke-width={mark === 'focus' ? 3 : 2}
				stroke-linejoin="round"
				stroke-dasharray={decided || moot ? undefined : '7 5'}
				class="fork-shape transition-[fill,stroke] duration-500 motion-reduce:transition-none {decided
					? 'fork-decided'
					: moot
						? 'fork-moot'
						: 'fork-open'}"
			/>
		</svg>
		<span
			class="absolute inset-y-0 right-6 left-6 flex flex-col items-center justify-center gap-0.5 text-center"
		>
			<span
				class="flex min-w-0 items-center gap-1.5 text-[0.6875rem] leading-4 {compact
					? 'hidden'
					: ''}"
			>
				{#if hidden}
					<Lock size={12} class="text-muted" aria-hidden="true" />
				{:else if decided}
					<Check size={13} strokeWidth={3} class="text-success-text" aria-hidden="true" />
				{:else}
					<CircleHelp size={13} strokeWidth={2.4} class="text-accent-text" aria-hidden="true" />
				{/if}
				{#if !isRestricted(d.task)}
					<TaskMark task={d.task} tip={false} />
					<span class="max-w-24 truncate text-muted">{titleOf(d.task, d.parent)}</span>
				{/if}
			</span>
			<span
				class="font-semibold text-balance [overflow-wrap:anywhere] {moot
					? 'text-muted line-through'
					: 'text-fg'} {compact
					? 'line-clamp-3 text-[1.1875rem] leading-6'
					: 'line-clamp-2 text-sm leading-[1.1rem]'}"
			>
				{question}
			</span>
		</span>
	{/snippet}
	{#if hidden}
		<div
			data-node={id}
			class="{base} {mark === 'dim' ? 'opacity-25' : ''}"
			style="{place}width:{W}px;height:{H}px"
			role="img"
			aria-label={label}
		>
			{@render body()}
		</div>
	{:else}
		<a
			{href}
			data-node={id}
			data-decision={d.id}
			draggable="false"
			class="{base} rounded-[2.5rem] focus-visible:ring-[3px] focus-visible:ring-ring {mark ===
			'dim'
				? 'opacity-25'
				: ''}"
			style="{place}width:{W}px;height:{H}px"
			aria-label={label}
			title={question}
		>
			{@render body()}
		</a>
	{/if}
{:else}
	{const state = $derived(
		node.kind === 'option' ? node.state : d.state === 'open' && !moot ? 'open' : 'lost'
	)}
	{const text = $derived(
		node.kind === 'option'
			? (node.option.title ?? '…')
			: t('graph.option.more', { count: node.options.length })
	)}
	{const pill = $derived(
		`${base} flex items-center justify-center gap-1.5 rounded-full border-[1.5px] px-3 font-medium focus-visible:ring-[3px] focus-visible:ring-ring ` +
			(compact ? 'text-[1.0625rem] leading-[1.25rem] ' : 'text-[0.8125rem] leading-4 ') +
			(mark === 'dim'
				? 'opacity-25 '
				: state === 'lost'
					? 'opacity-75 hover:opacity-100 focus-visible:opacity-100 '
					: '') +
			(mark === 'focus' ? 'ring-2 ring-accent ' : '') +
			(state === 'chosen'
				? 'border-success bg-success-soft text-success-text shadow-sm'
				: state === 'open'
					? 'border-dashed border-accent bg-surface text-fg'
					: 'border-dashed border-line-strong bg-surface text-muted')
	)}
	{const size = `width:${OPTION_W}px;height:${OPTION_H}px`}
	{#snippet inner()}
		{#if state === 'chosen'}
			<Check size={14} strokeWidth={3} class="shrink-0 animate-pop-in" aria-hidden="true" />
		{:else if state === 'open' && node.kind === 'option'}
			<span class="shrink-0 font-semibold text-accent-text" aria-hidden="true">?</span>
		{/if}
		<span
			class="line-clamp-2 min-w-0 text-center [overflow-wrap:anywhere] {state === 'lost' &&
			node.kind === 'option'
				? 'line-through'
				: ''}"
		>
			{text}
		</span>
	{/snippet}
	{#if node.kind === 'option' && canEdit && !hidden}
		<button
			type="button"
			data-node={id}
			data-option={node.option.id}
			class="{pill} cursor-pointer hover:shadow-md"
			style="{place}{size}"
			title={text}
			aria-label={optionText(node.option)}
			onclick={onchoose}
		>
			{@render inner()}
		</button>
	{:else if hidden}
		<div data-node={id} class={pill} style="{place}{size}" aria-hidden="true">
			{@render inner()}
		</div>
	{:else}
		<a
			{href}
			data-node={id}
			draggable="false"
			class={pill}
			style="{place}{size}"
			title={node.kind === 'more' ? node.options.map((o) => o.title).join(', ') : text}
			aria-label={node.kind === 'option'
				? optionText(node.option)
				: `${text}: ${node.options.map((o) => o.title).join(', ')}`}
		>
			{@render inner()}
		</a>
	{/if}
{/if}

<style>
	.fork-shape {
		filter: drop-shadow(0 1px 2px rgb(0 0 0 / 0.08));
	}
	.fork-open {
		stroke: var(--accent);
		fill: color-mix(in oklab, var(--accent) 12%, var(--surface));
	}
	.fork-decided {
		stroke: var(--success);
		fill: color-mix(in oklab, var(--success) 10%, var(--surface));
	}
	.fork-moot {
		stroke: var(--line-strong);
		fill: var(--surface);
	}
</style>
