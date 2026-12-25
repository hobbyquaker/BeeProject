<script lang="ts">
	/**
	 * One option as a card: number, picture, title, price, description. With `among` (all options
	 * of the decision) the price is compared: the cheapest is marked, the others show how much
	 * more they cost. With `onpick` it is a choice:
	 * the whole card can be clicked, and a real radio button behind it does the keyboard and the
	 * screen reader. Without it the card is only to read.
	 */
	import { Check, Expand } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { isRestricted, type DecisionOption } from '$lib/api';
	import { Badge } from '$lib/components/ui';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { Markdown } from '$lib/features/markdown';
	import Lightbox from '$lib/features/markdown/Lightbox.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { useCurrency } from './currency';
	import { keyForOption, priceMark, splitCover } from './logic';
	import { t } from './messages';

	interface Props {
		option: DecisionOption;
		index: number;
		/** Name of the radio group; the same for all options of a decision. */
		group: string;
		/** All options of the decision, to compare the prices. Without it the price stands alone. */
		among?: readonly DecisionOption[];
		picked?: boolean;
		/** The option that was decided on. */
		chosen?: boolean;
		/** Large for the review, small for the panel. */
		size?: 'sm' | 'lg';
		/** Quieter: another option has been decided on. */
		muted?: boolean;
		disabled?: boolean;
		onpick?: () => void;
		/** Buttons in the top right corner. */
		actions?: Snippet;
		/** At the bottom, instead of naming the tasks that depend on the option. */
		footer?: Snippet;
	}
	let {
		option,
		index,
		group,
		among,
		picked = false,
		chosen = false,
		size = 'sm',
		muted = false,
		disabled = false,
		onpick,
		actions,
		footer
	}: Props = $props();

	const uid = $props.id();
	const parts = $derived(splitCover(option.description));
	const large = $derived(size === 'lg');
	const currency = useCurrency();
	const mark = $derived(priceMark(option, among));
	const money = (cents: number) => formatMoney(cents, currency(), { whole: true });
	const on = $derived(onpick ? picked : chosen);
	/** What has to be done only if this one is chosen. */
	const named = $derived(option.tasks.flatMap((x) => (isRestricted(x) ? [] : titleOf(x))));
	let shown = $state<number | null>(null);
	let zoom = $state<HTMLButtonElement>();
	let broken = $state<string | null>(null);
	const cover = $derived(parts.cover && parts.cover.src !== broken ? parts.cover : null);

	function onclick(e: MouseEvent) {
		if (!onpick || disabled) return;
		// Links, pictures and buttons in the card do their own thing; the label reaches the radio.
		if ((e.target as Element).closest('a, button, input, label, summary, [data-no-pick]')) return;
		if (window.getSelection()?.toString()) return;
		onpick();
	}
</script>

<!-- The radio button inside is the control; the click on the card is a bonus for the mouse. -->
<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div
	class="group/option relative flex h-full flex-col overflow-hidden border bg-surface transition-[border-color,box-shadow,background-color,opacity,transform] duration-200
		{large ? 'rounded-2xl' : 'rounded-xl'}
		{on
		? 'border-accent shadow-md ring-2 ring-accent/60'
		: `border-line shadow-xs ${onpick && !disabled ? 'hover:border-line-strong hover:shadow-md' : ''}`}
		{onpick && !disabled ? 'cursor-pointer' : ''}
		{muted && !on ? 'opacity-75 focus-within:opacity-100 hover:opacity-100' : ''}
		{on
		? ''
		: 'has-[input[type=radio]:focus-visible]:outline-2 has-[input[type=radio]:focus-visible]:outline-offset-2 has-[input[type=radio]:focus-visible]:outline-ring'}"
	{onclick}
>
	{#if cover}
		<div class="relative shrink-0 overflow-hidden bg-sunken {large ? 'h-44 sm:h-52' : 'h-32'}">
			<img
				src={cover.src}
				alt={cover.alt}
				class="size-full object-cover"
				draggable="false"
				decoding="async"
				referrerpolicy="no-referrer"
				onerror={() => (broken = cover?.src ?? null)}
			/>
			<button
				bind:this={zoom}
				type="button"
				class="absolute right-2 bottom-2 inline-flex size-8 items-center justify-center rounded-md bg-black/50 text-white opacity-0 transition-opacity group-hover/option:opacity-100 hover:bg-black/70 focus-visible:opacity-100 touch:size-10 touch:opacity-100"
				aria-label={t('option.zoom', { title: option.title })}
				onclick={() => (shown = 0)}
			>
				<Expand size={15} aria-hidden="true" />
			</button>
		</div>
	{/if}
	<div class="relative flex flex-1 flex-col {large ? 'gap-3 p-5' : 'gap-1.5 p-3'}">
		{#if on}
			<div
				class="pointer-events-none absolute inset-0 bg-accent-soft opacity-60"
				aria-hidden="true"
			></div>
		{/if}
		<div class="relative flex items-start {large ? 'gap-3.5' : 'gap-2.5'}">
			{#if onpick}
				<input
					type="radio"
					id={uid}
					name={group}
					value={option.id}
					checked={picked}
					{disabled}
					class="peer absolute size-0 opacity-0"
					onchange={onpick}
				/>
			{/if}
			<span
				class="inline-flex shrink-0 items-center justify-center border font-semibold tabular transition-colors duration-150
					{large ? 'size-8 rounded-md text-[0.9375rem]' : 'size-5 rounded-sm text-[0.6875rem]'}
					{on
					? 'border-accent bg-accent text-on-accent'
					: 'border-line-strong bg-sunken text-muted group-hover/option:text-fg'}"
				aria-hidden="true"
			>
				{#if on}
					<Check size={large ? 18 : 13} strokeWidth={3} class="animate-pop-in" />
				{:else}
					{(large && keyForOption(index)) || index + 1}
				{/if}
			</span>
			<div class="min-w-0 flex-1 {large ? 'pt-0.5' : ''}">
				<svelte:element
					this={onpick ? 'label' : 'span'}
					for={onpick ? uid : undefined}
					class="block font-semibold text-pretty [overflow-wrap:anywhere] text-fg {large
						? 'text-lg leading-7 tracking-tight'
						: 'text-sm leading-5'}"
				>
					{option.title}
				</svelte:element>
				{#if chosen && !onpick}<span class="sr-only">({t('option.chosen')})</span>{/if}
			</div>
			{#if actions}
				<div class="-mt-1 -mr-1.5 flex shrink-0 items-center" data-no-pick>
					{@render actions()}
				</div>
			{/if}
		</div>
		{#if option.price_cents !== null}
			<p
				class="relative flex flex-wrap items-center gap-x-2.5 gap-y-1 {large
					? ''
					: 'pl-[1.875rem]'}"
				data-price
			>
				<span
					class="font-semibold tracking-tight text-fg tabular {large
						? 'text-[1.75rem] leading-9'
						: 'text-lg leading-6'}"
				>
					{money(option.price_cents)}
				</span>
				{#if mark.cheapest}
					<Badge tone="accent" size={large ? 'md' : 'sm'}>{t('price.cheapest')}</Badge>
				{:else if mark.more !== null}
					<span class="text-muted tabular {large ? 'text-[0.9375rem]' : 'text-xs'}">
						<span aria-hidden="true">{t('price.more', { money: money(mark.more) })}</span>
						<span class="sr-only">{t('price.moreLong', { money: money(mark.more) })}</span>
					</span>
				{/if}
			</p>
		{:else if mark.compared}
			<p
				class="relative text-muted {large
					? 'text-[0.9375rem] leading-9'
					: 'pl-[1.875rem] text-xs leading-6'}"
				data-price
			>
				{t('price.none')}
			</p>
		{/if}
		{#if parts.body}
			<div class="relative {large ? '' : 'pl-[1.875rem]'}">
				<Markdown source={parts.body} size="sm" class={large ? '' : '!text-[0.8125rem]'} />
			</div>
		{/if}
		{#if footer}
			{@render footer()}
		{:else if named.length}
			<p class="relative mt-auto text-muted {large ? 'text-[0.8125rem]' : 'pl-[1.875rem] text-xs'}">
				{t('need.only')} <span class="text-fg">{named.join(', ')}</span>
			</p>
		{/if}
	</div>
</div>
{#if cover}
	<Lightbox images={[cover]} bind:index={shown} onclose={() => zoom?.focus()} />
{/if}
