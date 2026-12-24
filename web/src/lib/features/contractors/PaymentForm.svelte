<script lang="ts">
	/**
	 * Enter a payment (a deposit, a part, the rest) or correct one. What is still open is already
	 * filled in; with less than that it says what remains.
	 */
	import { Trash2 } from '@lucide/svelte';
	import { onMount, untrack } from 'svelte';
	import { isApiError, type Commission, type Payment } from '$lib/api';
	import { Button, DateField, FormActions, Input, toast } from '$lib/components/ui';
	import { parseMoney, t as core, today } from '$lib/i18n/index.svelte';
	import { currencySymbol, money, moneyText } from './format';
	import { amount as priceOf } from './logic';
	import { t } from './messages';
	import { pay, unpay } from './steps.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		commission: Commission;
		/** The payment to correct, `null` for a new one. */
		payment: Payment | null;
		store: CommissionData;
		currency: string;
		onclose: () => void;
	}
	let { commission: c, payment, store, currency, onclose }: Props = $props();

	const first = untrack(() => payment);
	let amount = $state(moneyText(first ? first.amount_cents : untrack(() => c.open_cents)));
	let date = $state(first?.date ?? today());
	let dateInvalid = $state(false);
	let note = $state(first?.note ?? '');
	let busy = $state(false);
	let errors = $state<Record<string, string>>({});
	let field = $state<HTMLInputElement | null>(null);

	onMount(() => {
		field?.focus();
		field?.select();
	});

	const others = $derived(c.paid_cents - (first?.amount_cents ?? 0));
	/** What this payment leaves open; `null` while that cannot be said. */
	const left = $derived.by(() => {
		const [price, cents] = [priceOf(c), parseMoney(amount)];
		return price === null || cents === null || cents < 0 ? null : price - others - cents;
	});
	/** Words to tap instead of typing, by what this payment probably is. */
	const words = $derived(
		others === 0
			? [t('pay.deposit')]
			: left !== null && left <= 0
				? [t('pay.rest')]
				: [t('pay.part')]
	);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		errors = {};
		const cents = parseMoney(amount);
		// 0 stays possible for one that already is: "settled" without a price.
		if (cents === null || cents < 0 || (cents === 0 && first?.amount_cents !== 0))
			errors.amount_cents = t('error.money');
		if (!date) errors.date = t('error.payDate');
		if (cents === null || dateInvalid || Object.keys(errors).length > 0) return;
		const data = { amount_cents: cents, date, note: note.trim() || null };
		busy = true;
		try {
			if (!first) {
				if (await pay(store, c, data, currency)) onclose();
				return;
			}
			await store.updatePayment(first, data);
			onclose();
		} catch (err) {
			if (isApiError(err, 'validation') && err.fields.amount_cents)
				errors = { amount_cents: t('error.moneyHigh') };
			else toast.error(err);
		} finally {
			busy = false;
		}
	}
	async function remove() {
		if (busy || !first) return;
		busy = true;
		if (await unpay(store, c, [first])) onclose();
		busy = false;
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		e.preventDefault();
		e.stopPropagation();
		onclose();
	}
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<form
	class="@container w-full animate-fade-in rounded-lg bg-sunken/70 p-3"
	aria-label={first ? t('pay.edit') : t('do.payment')}
	onsubmit={submit}
	{onkeydown}
	novalidate
>
	<div class="grid grid-cols-2 items-start gap-3 @lg:grid-cols-[1fr_1fr_1.6fr]">
		<Input
			bind:ref={field}
			bind:value={amount}
			label={t('pay.amount')}
			error={errors.amount_cents}
			hint={left !== null && left > 0 ? t('pay.left', { money: money(left, currency) }) : undefined}
			inputmode="decimal"
			autocomplete="off"
			inputClass="tabular"
		>
			{#snippet trailing()}<span class="text-xs">{currencySymbol(currency)}</span>{/snippet}
		</Input>
		<DateField
			bind:value={date}
			bind:invalid={dateInvalid}
			label={t('pay.date')}
			error={errors.date}
			prefer="past"
			clearable={false}
		/>
		<div class="col-span-2 @lg:col-span-1">
			<Input
				bind:value={note}
				label={t('pay.note')}
				optional
				maxlength={300}
				placeholder={t('pay.notePlaceholder')}
				autocomplete="off"
			/>
			{#if !note.trim()}
				<div class="mt-1.5 flex gap-1.5">
					{#each words as word (word)}
						<button
							type="button"
							class="rounded-full border border-line bg-surface px-2.5 py-0.5 text-xs text-muted transition-colors hover:border-accent hover:text-fg touch:min-h-9 touch:px-3.5"
							onclick={() => (note = word)}
						>
							{word}
						</button>
					{/each}
				</div>
			{/if}
		</div>
	</div>
	<div class="mt-3">
		<FormActions submit={first ? core('common.save') : t('pay.save')} {busy} oncancel={onclose}>
			{#if first}
				<Button size="sm" variant="ghost" icon={Trash2} onclick={() => void remove()}>
					{core('common.remove')}
				</Button>
			{/if}
		</FormActions>
	</div>
</form>
