<script lang="ts">
	/**
	 * The distance to a day in words, with the date as tooltip: "in 34 days", "today",
	 * "3 days ago". For a project's target date and for appointments.
	 */
	import { CalendarHeart } from '@lucide/svelte';
	import { daysFromToday, formatCountdown, formatDate } from '$lib/i18n/index.svelte';
	import Tooltip from './Tooltip.svelte';

	interface Props {
		/** `YYYY-MM-DD`. */
		date: string;
		/** `chip` is a small pill with an icon, `text` only the words. */
		variant?: 'chip' | 'text';
		class?: string;
	}
	let { date, variant = 'chip', class: className = '' }: Props = $props();

	const diff = $derived(daysFromToday(date));
	const tone = $derived(
		diff < 0
			? 'bg-sunken text-muted'
			: diff <= 7
				? 'bg-warning-soft text-warning-text'
				: 'bg-accent-soft text-accent-text'
	);
</script>

<Tooltip text={formatDate(date, 'long')}>
	{#if variant === 'chip'}
		<span
			class="inline-flex h-6 shrink-0 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium whitespace-nowrap {tone} {className}"
		>
			<CalendarHeart size={13} aria-hidden="true" />
			<time datetime={date}>{formatCountdown(date)}</time>
		</span>
	{:else}
		<time datetime={date} class={className}>{formatCountdown(date)}</time>
	{/if}
</Tooltip>
