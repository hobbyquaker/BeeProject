<script lang="ts">
	/**
	 * What was paid for a booking. One payment that covers everything is one line; with a deposit
	 * it is a small account: the payments, then what is still open.
	 */
	import { CircleCheck } from '@lucide/svelte';
	import type { Commission, Payment } from '$lib/api';
	import { formatDate } from '$lib/i18n/index.svelte';
	import { money } from './format';
	import { isBooked } from './logic';
	import { t } from './messages';

	interface Props {
		commission: Commission;
		currency: string;
		/** Makes the payments buttons that open them for a correction. */
		onpick?: (p: Payment) => void;
	}
	let { commission: c, currency, onpick }: Props = $props();

	const only = $derived(c.paid && c.payments.length === 1 ? c.payments[0] : null);
	/** A payment of 0 only says "settled". */
	const list = $derived(c.payments.filter((p) => p.amount_cents > 0));
	const button =
		'-mx-1.5 rounded-md px-1.5 text-left transition-colors hover:bg-hover touch:min-h-10';
</script>

{#snippet done(p: Payment)}
	<CircleCheck size={14} class="shrink-0" aria-hidden="true" />
	<span class="[overflow-wrap:anywhere]">
		{t('paidOn', { date: formatDate(p.date) })}{#if p.note}<span
				class="font-normal text-muted before:mx-1.5 before:content-['·']"
			>
				{p.note}
			</span>{/if}
	</span>
{/snippet}
{#snippet line(p: Payment)}
	<span class="min-w-0 flex-1 [overflow-wrap:anywhere] text-fg">
		{p.note ?? t('pay.one')}
		<span class="ml-1.5 whitespace-nowrap text-muted">{formatDate(p.date)}</span>
	</span>
	<span class="shrink-0 text-fg tabular">{money(p.amount_cents, currency)}</span>
{/snippet}

{#if only}
	{#if onpick}
		<button
			type="button"
			class="flex items-center gap-2 self-start py-0.5 text-[0.8125rem] font-medium text-success-text {button}"
			title={t('pay.edit')}
			onclick={() => onpick(only)}
		>
			{@render done(only)}
		</button>
	{:else}
		<p class="flex items-center gap-2 text-[0.8125rem] font-medium text-success-text">
			{@render done(only)}
		</p>
	{/if}
{:else if c.payments.length > 0}
	<div class="max-w-md rounded-lg border border-line px-3 py-1.5 text-[0.8125rem]">
		<ul aria-label={t('pay.list')}>
			{#each list as p (p.id)}
				<li>
					{#if onpick}
						<button
							type="button"
							class="flex w-[calc(100%+0.75rem)] items-baseline gap-3 py-1 touch:items-center {button}"
							title={t('pay.edit')}
							onclick={() => onpick(p)}
						>
							{@render line(p)}
						</button>
					{:else}
						<p class="flex items-baseline gap-3 py-1">{@render line(p)}</p>
					{/if}
				</li>
			{/each}
		</ul>
		{#if c.paid}
			<p
				class="mt-1 flex items-center gap-1.5 border-t border-line pt-1.5 pb-0.5 font-medium text-success-text"
			>
				<CircleCheck size={14} class="shrink-0" aria-hidden="true" />
				{t('pay.all')}
			</p>
		{:else if isBooked(c) && c.open_cents !== null}
			<p
				class="mt-1 flex items-baseline justify-between gap-3 border-t border-line pt-1.5 pb-0.5 font-semibold text-fg"
			>
				{t('pay.open')}
				<span class="tabular">{money(c.open_cents, currency)}</span>
			</p>
		{/if}
	</div>
{/if}
