<script lang="ts">
	/** The answer at the top: what to buy next and what it costs, then the other sums as filters. */
	import { ShoppingBasket } from '@lucide/svelte';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import type { Headline, StateFilter } from './logic';
	import { t } from './messages';

	interface Props {
		figures: Headline;
		state: StateFilter;
		onpick: (state: StateFilter) => void;
	}
	let { figures, state, onpick }: Props = $props();

	const money = (cents: number) => formatMoney(cents, currentProject.currency);
	const cells = $derived([
		{
			id: 'open' as const,
			label: t('overview.open'),
			value: money(figures.open.cents),
			hint: t('items', { count: figures.open.count }),
			dot: 'bg-accent'
		},
		{
			id: 'ordered' as const,
			label: t('overview.ordered'),
			value: money(figures.ordered.cents),
			hint: t('items', { count: figures.ordered.count }),
			dot: 'bg-info'
		},
		{
			id: 'bought' as const,
			label: t('overview.bought'),
			value: money(figures.bought.cents),
			hint: t('items', { count: figures.bought.count }),
			dot: 'bg-success'
		},
		{
			id: 'unpriced' as const,
			label: t('overview.unpriced'),
			value: String(figures.open.unpriced),
			hint:
				figures.open.unpriced === 0
					? t('overview.unpricedNone')
					: currentProject.canEdit
						? t('overview.unpricedHint')
						: t('items', { count: figures.open.unpriced }),
			dot: 'bg-line-strong'
		}
	]);
</script>

<div class="grid gap-3 px-4 sm:px-6 lg:grid-cols-[minmax(17rem,1fr)_2fr] lg:px-8">
	<div class="relative overflow-hidden rounded-xl bg-accent-soft p-4 sm:p-5">
		<ShoppingBasket
			size={104}
			strokeWidth={1.25}
			class="pointer-events-none absolute -right-4 -bottom-5 text-accent-text opacity-15"
			aria-hidden="true"
		/>
		<p class="text-[0.8125rem] font-semibold text-accent-text">{t('overview.next')}</p>
		{#if figures.next.count > 0}
			<p class="mt-1 text-3xl leading-10 font-semibold tracking-tight text-fg tabular">
				{money(figures.next.cents)}
			</p>
			<p class="mt-0.5 text-[0.8125rem] text-muted">
				{t('overview.nextHint', {
					items: t('items', { count: figures.next.count }),
					tasks: t('overview.tasks', { count: figures.next.tasks })
				})}{#if figures.next.unpriced > 0}, {t('unpriced', {
						count: figures.next.unpriced
					})}{/if}
			</p>
		{:else}
			<p class="mt-2 text-lg font-semibold text-fg">{t('overview.nextNone')}</p>
		{/if}
	</div>
	<div
		class="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-line bg-line shadow-xs sm:grid-cols-4"
	>
		{#each cells as c (c.id)}
			<button
				type="button"
				aria-pressed={state === c.id}
				onclick={() => onpick(c.id)}
				class="flex flex-col items-start justify-center bg-surface px-3.5 py-2.5 text-left -outline-offset-2 transition-colors hover:bg-canvas sm:px-4 sm:py-4"
			>
				<span class="flex items-center gap-1.5 text-xs text-muted">
					<span class="size-1.5 shrink-0 rounded-full {c.dot}" aria-hidden="true"></span>
					{c.label}
				</span>
				<span class="mt-1 text-lg leading-7 font-semibold tracking-tight text-fg tabular">
					{c.value}
				</span>
				<span class="text-xs text-subtle max-sm:sr-only">{c.hint}</span>
			</button>
		{/each}
	</div>
</div>
