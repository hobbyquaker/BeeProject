<script lang="ts">
	/**
	 * A month to pick a day from. Dates are `YYYY-MM-DD` strings, as in the API.
	 *
	 *   <Calendar value={task.due_date} onchange={(date) => save(date)} />
	 *
	 * Usually inside a Popover. Arrow keys move, Page Up / Down change the month, Enter picks.
	 */
	import { CalendarDate, parseDate as parse } from '@internationalized/date';
	import { ChevronLeft, ChevronRight } from '@lucide/svelte';
	import { Calendar as C } from 'bits-ui';
	import { i18n, t, today } from '$lib/i18n/index.svelte';

	interface Props {
		value?: string | null;
		onchange?: (value: string) => void;
		/** A second day to mark (the other end of the period); the days between are tinted. */
		marked?: string | null;
		/** First and last day that can be picked. */
		min?: string | null;
		max?: string | null;
		/** Days as large as a fingertip, over the full width (the sheet on a phone). */
		large?: boolean;
		/** Accessible name. */
		label?: string;
		/** Move the focus into the month when it appears. */
		autofocus?: boolean;
		class?: string;
	}
	let {
		value = $bindable(null),
		onchange,
		marked = null,
		min = null,
		max = null,
		large = false,
		label,
		autofocus = false,
		class: className = ''
	}: Props = $props();

	function read(date: string | null | undefined): CalendarDate | undefined {
		try {
			return date ? parse(date) : undefined;
		} catch {
			return undefined;
		}
	}
	const selected = $derived(read(value));
	const between = (date: string) =>
		!!value &&
		!!marked &&
		date > (value < marked ? value : marked) &&
		date < (value < marked ? marked : value);
	const nav =
		'inline-flex size-8 items-center justify-center rounded-md text-muted transition-colors hover:bg-hover hover:text-fg disabled:pointer-events-none disabled:opacity-40 touch:size-11';
</script>

<C.Root
	type="single"
	value={selected}
	placeholder={selected ?? read(min && min > today() ? min : today())}
	minValue={read(min)}
	maxValue={read(max)}
	onValueChange={(v) => {
		// A click on the chosen day would clear it; clearing has its own button.
		const next = v?.toString() ?? value;
		if (!next || next === value) return;
		value = next;
		onchange?.(next);
	}}
	locale={i18n.tag}
	weekStartsOn={1}
	fixedWeeks
	weekdayFormat="short"
	initialFocus={autofocus}
	calendarLabel={label}
	class="w-full select-none {className}"
>
	{#snippet children({ months, weekdays })}
		<C.Header class="flex items-center justify-between pb-1">
			<C.PrevButton class={nav} aria-label={t('date.prevMonth')}>
				<ChevronLeft size={16} aria-hidden="true" />
			</C.PrevButton>
			<C.Heading class="text-sm font-semibold text-fg" />
			<C.NextButton class={nav} aria-label={t('date.nextMonth')}>
				<ChevronRight size={16} aria-hidden="true" />
			</C.NextButton>
		</C.Header>
		{#each months as month (month.value.toString())}
			<C.Grid class="w-full border-collapse">
				<C.GridHead>
					<C.GridRow class="flex">
						{#each weekdays as day, i (i)}
							<C.HeadCell class="flex-1 py-1 text-[0.6875rem] font-medium text-subtle">
								{day.slice(0, 2)}
							</C.HeadCell>
						{/each}
					</C.GridRow>
				</C.GridHead>
				<C.GridBody>
					{#each month.weeks as week (week[0].toString())}
						<C.GridRow class="flex">
							{#each week as date (date.toString())}
								<C.Cell {date} month={month.value} class="flex flex-1 justify-center py-px">
									<C.Day
										class="relative inline-flex cursor-pointer items-center justify-center text-[0.8125rem] tabular transition-colors hover:bg-hover data-[disabled]:pointer-events-none data-[disabled]:opacity-30 data-[outside-month]:text-subtle data-[outside-month]:opacity-60 data-[selected]:bg-accent data-[selected]:font-semibold data-[selected]:text-on-accent [&[data-today]:not([data-selected])]:font-bold [&[data-today]:not([data-selected])]:text-accent-text
										{large ? 'h-11 w-full max-w-12 text-base!' : 'size-8 touch:size-10'}
										{between(date.toString()) ? 'w-full! max-w-none! rounded-none bg-accent-soft' : 'rounded-md'}
										{date.toString() === marked ? 'bg-accent-soft ring-1 ring-line-strong ring-inset' : ''}"
									>
										{date.day}
									</C.Day>
								</C.Cell>
							{/each}
						</C.GridRow>
					{/each}
				</C.GridBody>
			</C.Grid>
		{/each}
	{/snippet}
</C.Root>
