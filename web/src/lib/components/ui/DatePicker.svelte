<script lang="ts">
	/**
	 * A date behind a button of your own: the month and a line to type into open in a popover, on a phone as
	 * a sheet. For a field in a form use DateField.
	 *
	 *   <DatePicker value={task.due_date} label="Due" onchange={(date) => save(date || null)}>
	 *     {#snippet trigger(props)}<button {...props}>{formatDay(task.due_date)}</button>{/snippet}
	 *   </DatePicker>
	 */
	import type { Snippet } from 'svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import type { DateLimits } from './date-draft.svelte';
	import DatePanel from './DatePanel.svelte';
	import Dialog from './Dialog.svelte';
	import Popover from './Popover.svelte';

	interface Props extends DateLimits {
		value: string | null | undefined;
		label: string;
		/** A day, or `''` for none. Only when it changed. */
		onchange?: (date: string) => void;
		open?: boolean;
		/** The other end of the period, marked in the month. */
		marked?: string | null;
		clearable?: boolean;
		trigger: Snippet<[Record<string, unknown>]>;
	}
	let {
		value,
		label,
		onchange,
		open = $bindable(false),
		marked,
		clearable = true,
		min,
		max,
		prefer,
		trigger
	}: Props = $props();

	function onpick(date: string) {
		open = false;
		if (date !== (value ?? '')) onchange?.(date);
	}
</script>

{#snippet panel(large: boolean)}
	<DatePanel {value} {onpick} {label} {marked} {clearable} {min} {max} {prefer} {large} entry />
{/snippet}

{#if viewport.isMobile}
	{@render trigger({
		onclick: () => (open = true),
		'aria-haspopup': 'dialog',
		'aria-expanded': open,
		'data-state': open ? 'open' : 'closed'
	})}
	<Dialog bind:open title={label} size="sm">{@render panel(true)}</Dialog>
{:else}
	<Popover bind:open {label} {trigger} class="w-80 p-3">{@render panel(false)}</Popover>
{/if}
