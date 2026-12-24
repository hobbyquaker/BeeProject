<script lang="ts">
	/**
	 * The inside of every date picker: a few shortcuts, a month, "no date", and (with `entry`) a line to
	 * type into. DateField and DatePicker put it into a popover or, on a phone, a sheet.
	 */
	import { CornerDownLeft, X } from '@lucide/svelte';
	import { formatCountdown, formatDate, t, today } from '$lib/i18n/index.svelte';
	import { addDays, nextSaturday } from '$lib/utils/dates';
	import Button from './Button.svelte';
	import Calendar from './Calendar.svelte';
	import { DateDraft, type DateLimits } from './date-draft.svelte';
	import Input from './Input.svelte';

	interface Props extends DateLimits {
		value: string | null | undefined;
		/** A day, or `''` for none. */
		onpick: (date: string) => void;
		label?: string;
		/** The other end of the period. */
		marked?: string | null;
		/** Offer "no date". */
		clearable?: boolean;
		/** What is typed in the field outside. */
		draft?: DateDraft;
		/** Show a line to type into. */
		entry?: boolean;
		large?: boolean;
	}
	let {
		value,
		onpick,
		label,
		marked,
		min,
		max,
		prefer = 'future',
		clearable = true,
		draft,
		entry = false,
		large = false
	}: Props = $props();

	const own = new DateDraft(() => ({ min, max, prefer }));
	const typed = $derived(draft ?? own);
	const quick = $derived.by(() => {
		const now = today();
		const days =
			prefer === 'past'
				? [
						{ label: t('date.today'), date: now },
						{ label: t('date.yesterday'), date: addDays(now, -1) }
					]
				: [
						{ label: t('date.today'), date: now },
						{ label: t('date.tomorrow'), date: addDays(now, 1) },
						{ label: t('date.weekend'), date: nextSaturday(now) },
						{ label: t('date.week'), date: addDays(now, 7) }
					];
		return days.filter((d) => !(min && d.date < min) && !(max && d.date > max));
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter') return;
		e.preventDefault();
		const date = own.take();
		if (date !== null) onpick(date);
		else if (own.text === null) onpick(value ?? '');
	}
</script>

{#if entry}
	<Input
		value={own.shown(value)}
		oninput={(e) => own.type(e.currentTarget.value)}
		{onkeydown}
		onfocus={(e) => e.currentTarget.select()}
		aria-label={t('date.type')}
		placeholder={t('date.typePlaceholder')}
		error={own.message}
		enterkeyhint="done"
		autocomplete="off"
		spellcheck={false}
		class="mb-2"
	/>
{/if}
<div aria-live="polite">
	{#if typed.date}
		<button
			type="button"
			tabindex={entry ? 0 : -1}
			class="mb-2 flex min-h-[3.875rem] w-full animate-fade-in items-center gap-2 rounded-md bg-accent-soft px-3 py-1.5 text-left text-[0.8125rem] font-medium text-accent-text touch:min-h-[5.375rem] touch:text-base"
			onclick={() => typed.date && onpick(typed.date)}
		>
			<span class="min-w-0 flex-1">
				{formatDate(typed.date, 'long')}
				<span class="block text-xs font-normal">{formatCountdown(typed.date)}</span>
			</span>
			<CornerDownLeft size={14} class="shrink-0" aria-hidden="true" />
		</button>
	{/if}
</div>
{#if !typed.date && quick.length}
	<div class="mb-2 grid grid-cols-2 gap-1.5">
		{#each quick as q (q.label)}
			<Button size="sm" class="justify-between!" onclick={() => onpick(q.date)}>
				{q.label}
				<span class="text-xs font-normal text-subtle tabular">{formatDate(q.date)}</span>
			</Button>
		{/each}
	</div>
{/if}
<Calendar
	value={typed.date ?? (value || null)}
	{marked}
	{min}
	{max}
	{label}
	{large}
	onchange={onpick}
/>
{#if clearable && value}
	<Button size="sm" variant="ghost" icon={X} block class="mt-1" onclick={() => onpick('')}>
		{t('date.clear')}
	</Button>
{/if}
