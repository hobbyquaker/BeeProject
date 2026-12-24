<script lang="ts">
	/** A due date, coloured when it presses. */
	import { CalendarClock } from '@lucide/svelte';
	import { Tooltip } from '$lib/components/ui';
	import { daysFromToday, formatDate, formatDay } from '$lib/i18n/index.svelte';
	import { dueTone } from './logic';
	import { reasonText } from './messages';

	let { date }: { date: string } = $props();

	const tone = $derived(dueTone(date));
	const words = $derived(reasonText({ kind: 'due', days: daysFromToday(date) }).text);
	const tones = {
		late: 'text-danger-text font-medium',
		soon: 'text-warning-text',
		later: 'text-muted'
	};
</script>

<Tooltip text="{formatDate(date, 'long')} · {words}">
	<span
		class="relative z-10 inline-flex items-center gap-1 text-xs whitespace-nowrap {tones[tone]}"
	>
		<CalendarClock size={13} strokeWidth={1.9} aria-hidden="true" />
		<time datetime={date}>{formatDay(date)}</time>
		<span class="sr-only">{words}</span>
	</span>
</Tooltip>
