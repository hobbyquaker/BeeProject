<script lang="ts">
	/** The small question of a step: the price of a quote, the date, what it cost in the end,
	 *  the name of the subtask it becomes. */
	import { onMount, untrack } from 'svelte';
	import { Checkbox, FormActions, Input } from '$lib/components/ui';
	import { formatMoney, parseMoney, t as core } from '$lib/i18n/index.svelte';
	import AppointmentFields from './AppointmentFields.svelte';
	import { currencySymbol, moneyText } from './format';
	import { appointmentData, checkDraft } from './logic';
	import { t } from './messages';
	import type { StepRunner } from './steps.svelte';

	let { step, currency }: { step: StepRunner; currency: string } = $props();

	const c = untrack(() => step.commission);
	const kind = untrack(() => step.asking)!;
	let price = $state(
		moneyText(kind === 'quote' ? c.quote_cents : (c.final_cents ?? c.quote_cents))
	);
	let start = $state(c.appointment_start ?? '');
	let end = $state(c.appointment_end ?? '');
	let startTime = $state(c.appointment_start_time ?? '');
	let endTime = $state(c.appointment_end_time ?? '');
	let datesInvalid = $state(false);
	let paid = $state(false);
	let name = $state('');
	let error = $state<string | null>(null);
	let endError = $state<string | null>(null);
	let startTimeError = $state<string | null>(null);
	let endTimeError = $state<string | null>(null);
	let first = $state<HTMLInputElement | null>(null);

	/** What the entered amount leaves to pay after the payments so far, `null` while it is not known. */
	const rest = $derived.by(() => {
		const cents = parseMoney(price);
		return cents === null ? null : cents - c.paid_cents;
	});
	/** Nothing to ask when the payments so far cover it. */
	const asksPaid = $derived(c.payments.length === 0 || (rest === null ? !c.paid : rest > 0));
	const hint = $derived(
		[
			c.quote_cents !== null
				? t('ask.finalHint', { money: formatMoney(c.quote_cents, currency) })
				: '',
			c.paid_cents > 0 ? t('ask.paidHint', { money: formatMoney(c.paid_cents, currency) }) : ''
		]
			.filter(Boolean)
			.join(' ')
	);

	onMount(() => {
		first?.focus();
		if (kind !== 'date') first?.select();
	});

	function submit(e: SubmitEvent) {
		e.preventDefault();
		error = endError = startTimeError = endTimeError = null;
		if (kind === 'date') {
			if (datesInvalid) return;
			const draft = {
				appointment_start: start,
				appointment_end: end,
				appointment_start_time: startTime,
				appointment_end_time: endTime
			};
			const wrong = checkDraft(draft);
			if (!start) error = t('error.start');
			if (wrong.includes('appointment_end')) endError = t('error.end');
			if (wrong.includes('appointment_start_time')) startTimeError = t('error.startTime');
			if (wrong.includes('appointment_end_time')) endTimeError = t('error.endTime');
			if (start && wrong.length === 0) void step.answer(appointmentData(draft));
			return;
		}
		if (kind === 'name') {
			if (name.trim()) void step.splitAs(name.trim());
			else error = t('error.title');
			return;
		}
		const cents = parseMoney(price);
		if (price.trim() && (cents === null || cents < 0)) {
			error = t('error.money');
			return;
		}
		if (kind === 'quote') void step.answer({ state: 'quoted', quote_cents: cents });
		else if (kind === 'pay') void step.answer({ paid: true, final_cents: cents });
		else
			void step.answer({
				state: 'done',
				final_cents: cents,
				...(paid && asksPaid ? { paid } : {})
			});
	}

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		e.preventDefault();
		e.stopPropagation();
		step.asking = null;
	}
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<form
	class="flex w-full animate-fade-in flex-wrap items-end gap-x-3 gap-y-2.5 rounded-lg bg-sunken/70 p-3"
	onsubmit={submit}
	{onkeydown}
	novalidate
>
	{#if kind === 'date'}
		<AppointmentFields
			bind:start
			bind:end
			bind:startTime
			bind:endTime
			bind:invalid={datesInvalid}
			startLabel={t('ask.start')}
			endLabel={t('ask.end')}
			startError={error}
			{endError}
			{startTimeError}
			{endTimeError}
			endOptional
			autofocus
			class="w-80 max-w-full"
		/>
	{:else if kind === 'name'}
		<Input
			bind:ref={first}
			bind:value={name}
			{error}
			label={t('form.subtaskName')}
			placeholder={t('form.subtaskPlaceholder')}
			hint={t('form.asSubtaskHint')}
			maxlength={300}
			autocomplete="off"
			class="min-w-0 flex-1 basis-60"
		/>
	{:else}
		<Input
			bind:ref={first}
			bind:value={price}
			{error}
			label={t(kind === 'quote' ? 'ask.quote' : 'ask.final')}
			hint={(kind !== 'quote' && hint) || undefined}
			inputmode="decimal"
			autocomplete="off"
			inputClass="tabular"
			class="w-60 max-w-full"
		>
			{#snippet trailing()}<span class="text-xs">{currencySymbol(currency)}</span>{/snippet}
		</Input>
		{#if kind === 'final' && asksPaid}
			<Checkbox
				bind:checked={paid}
				label={c.paid_cents > 0 && rest !== null
					? t('ask.paidRest', { money: formatMoney(rest, currency, { whole: true }) })
					: t('ask.paid')}
				class="self-center"
			/>
		{/if}
	{/if}
	<div class="ml-auto">
		<FormActions
			submit={kind === 'name'
				? core('common.create')
				: kind === 'final'
					? t('ask.done')
					: kind === 'pay'
						? t('paid')
						: core('common.save')}
			busy={step.busy}
			oncancel={() => (step.asking = null)}
		/>
	</div>
</form>
