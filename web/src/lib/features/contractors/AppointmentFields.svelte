<script lang="ts">
	/**
	 * When somebody comes: the day or the period, and under each day its time, for who knows it. Without a
	 * time it is whole days. All fields are there from the start: one that appeared on leaving the date would push
	 * the button away under the click on it.
	 */
	import { DateRangeField, TimeField } from '$lib/components/ui';
	import { t } from './messages';

	interface Props {
		start: string;
		end: string;
		startTime: string;
		endTime: string;
		/** One of the fields holds a text that is no date or time. */
		invalid?: boolean;
		startLabel: string;
		endLabel: string;
		endHint?: string;
		/** Say that everything but the day may stay empty. */
		endOptional?: boolean;
		startError?: string | null;
		endError?: string | null;
		startTimeError?: string | null;
		endTimeError?: string | null;
		autofocus?: boolean;
		class?: string;
	}
	let {
		start = $bindable(),
		end = $bindable(),
		startTime = $bindable(),
		endTime = $bindable(),
		invalid = $bindable(false),
		startLabel,
		endLabel,
		endHint,
		endOptional,
		startError,
		endError,
		startTimeError,
		endTimeError,
		autofocus = false,
		class: className = ''
	}: Props = $props();

	let datesInvalid = $state(false);
	let startInvalid = $state(false);
	let endInvalid = $state(false);
	$effect(() => {
		invalid = datesInvalid || startInvalid || endInvalid;
	});

	/** Without a day there is no time either. */
	function onchange(date: string) {
		if (!date) startTime = endTime = '';
	}
</script>

<div class="flex flex-col gap-3 {className}">
	<DateRangeField
		bind:start
		bind:end
		bind:invalid={datesInvalid}
		{startLabel}
		{endLabel}
		{endHint}
		{startError}
		{endError}
		{endOptional}
		{autofocus}
		{onchange}
	/>
	<div class="grid grid-cols-2 items-start gap-3">
		<TimeField
			bind:value={startTime}
			bind:invalid={startInvalid}
			label={t('form.time')}
			error={startTimeError}
			optional={endOptional}
		/>
		<TimeField
			bind:value={endTime}
			bind:invalid={endInvalid}
			label={t('form.endTime')}
			error={endTimeError}
			optional={endOptional}
		/>
	</div>
</div>
