<script lang="ts">
	/**
	 * "From – to" as two date fields that know each other: the month shows the days between, the end cannot
	 * lie before the start, and moving the start past the end takes the end along.
	 *
	 *   <DateRangeField bind:start bind:end startLabel="Appointment" endLabel="Until" endOptional />
	 *
	 * Everything about the single field: DateField.
	 */
	import { addDays, daysBetween } from '$lib/utils/dates';
	import type { DateLimits } from './date-draft.svelte';
	import DateField from './DateField.svelte';
	import type { Size } from './types';

	interface Props extends DateLimits {
		start?: string | null;
		end?: string | null;
		startLabel: string;
		endLabel: string;
		startHint?: string;
		endHint?: string;
		startError?: string | null;
		endError?: string | null;
		optional?: boolean;
		endOptional?: boolean;
		/** One of the two holds a text that is not a date. */
		invalid?: boolean;
		onchange?: (start: string, end: string) => void;
		readonly?: boolean;
		disabled?: boolean;
		autofocus?: boolean;
		size?: Size;
		class?: string;
	}
	let {
		start = $bindable(''),
		end = $bindable(''),
		startLabel,
		endLabel,
		startHint,
		endHint,
		startError,
		endError,
		optional,
		endOptional,
		invalid = $bindable(false),
		onchange,
		min,
		max,
		prefer,
		readonly = false,
		disabled = false,
		autofocus = false,
		size = 'md',
		class: className = ''
	}: Props = $props();

	let startInvalid = $state(false);
	let endInvalid = $state(false);
	$effect(() => {
		invalid = startInvalid || endInvalid;
	});

	function setStart(date: string) {
		if (date && end && date > end) end = addDays(date, start ? daysBetween(start, end) : 0);
		start = date;
		onchange?.(start, end ?? '');
	}
	function setEnd(date: string) {
		end = date;
		onchange?.(start ?? '', end);
	}
</script>

<div class="grid grid-cols-2 items-start gap-3 {className}">
	<DateField
		value={start}
		onchange={setStart}
		bind:invalid={startInvalid}
		label={startLabel}
		hint={startHint}
		error={startError}
		marked={end}
		{optional}
		{min}
		{max}
		{prefer}
		{readonly}
		{disabled}
		{autofocus}
		{size}
	/>
	<DateField
		value={end}
		onchange={setEnd}
		bind:invalid={endInvalid}
		label={endLabel}
		hint={endHint}
		error={endError}
		marked={start}
		optional={endOptional}
		min={start || min}
		{max}
		{prefer}
		{readonly}
		{disabled}
		{size}
	/>
</div>
