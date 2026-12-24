<script lang="ts">
	/** One booking in the overview's list; a click unfolds everything about it. */
	import { CalendarDays, ChevronDown } from '@lucide/svelte';
	import { tick } from 'svelte';
	import type { Commission } from '$lib/api';
	import CommissionCard from './CommissionCard.svelte';
	import { appointmentText, headingOf, money, nameOf } from './format';
	import { amount, isBooked, partlyPaid } from './logic';
	import { t } from './messages';
	import StateBadge from './StateBadge.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		commission: Commission;
		store: CommissionData;
		currency: string;
		canEdit: boolean;
	}
	let { commission: c, store, currency, canEdit }: Props = $props();
	let open = $state(false);
	let row = $state<HTMLElement | null>(null);

	/** The button that was used is gone afterwards, so its counterpart takes the focus. */
	async function toggle() {
		open = !open;
		await tick();
		row?.querySelector<HTMLElement>('[aria-expanded]:not([aria-haspopup])')?.focus();
	}
	const rejected = $derived(c.state === 'rejected');
</script>

<div bind:this={row}>
	{#if open}
		<div class="bg-canvas/60">
			<CommissionCard commission={c} {store} {currency} {canEdit} oncollapse={toggle} />
		</div>
	{:else}
		<button
			type="button"
			aria-expanded="false"
			aria-label={t('all.show', { name: nameOf(c) })}
			class="group/row flex w-full items-center gap-3 px-3.5 py-2.5 text-left -outline-offset-2 transition-colors hover:bg-hover sm:px-4"
			onclick={toggle}
		>
			<span class="min-w-0 flex-1">
				<span
					class="block leading-5 font-medium [overflow-wrap:anywhere] {rejected
						? 'text-subtle'
						: 'text-fg'}"
				>
					{headingOf(c)}
				</span>
				<span class="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted">
					<StateBadge commission={c} />
					{#if c.contractor && c.title}<span class="[overflow-wrap:anywhere]">{c.title}</span>{/if}
					{#if c.appointment_start}
						<span class="inline-flex items-center gap-1 whitespace-nowrap">
							<CalendarDays size={12} aria-hidden="true" />
							{appointmentText(c)}
						</span>
					{/if}
				</span>
			</span>
			<span class="shrink-0 text-right tabular">
				{#if amount(c) !== null}
					<span
						class="block leading-5 font-medium {rejected ? 'text-subtle line-through' : 'text-fg'}"
					>
						{money(amount(c), currency)}
					</span>
				{/if}
				{#if partlyPaid(c) && c.open_cents !== null}
					<span class="mt-0.5 block text-xs text-muted">
						{t('pay.stillOpen', { money: money(c.open_cents, currency) })}
					</span>
				{:else if c.paid_cents > 0 && !isBooked(c)}
					<span class="mt-0.5 block text-xs text-muted">
						{t('sum.paid', { money: money(c.paid_cents, currency) })}
					</span>
				{/if}
			</span>
			<ChevronDown
				size={16}
				class="shrink-0 text-subtle transition-colors group-hover/row:text-fg"
				aria-hidden="true"
			/>
		</button>
	{/if}
</div>
