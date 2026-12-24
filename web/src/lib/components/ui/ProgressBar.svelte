<script lang="ts">
	/** A thin progress bar (subtasks done, items bought). */
	interface Props {
		value: number;
		max: number;
		/** Accessible name, e.g. "3 of 5 subtasks done". */
		label?: string;
		tone?: 'accent' | 'success';
		class?: string;
	}
	let { value, max, label, tone = 'accent', class: className = '' }: Props = $props();

	const ratio = $derived(max > 0 ? Math.min(1, Math.max(0, value / max)) : 0);
	const full = $derived(max > 0 && value >= max);
</script>

<div
	class="h-1.5 min-w-8 overflow-hidden rounded-full bg-sunken {className}"
	role="progressbar"
	aria-valuemin={0}
	aria-valuemax={max}
	aria-valuenow={value}
	aria-label={label}
>
	<div
		class="h-full rounded-full transition-[width,background-color] duration-300 ease-out {full ||
		tone === 'success'
			? 'bg-success'
			: 'bg-accent'}"
		style="width: {ratio * 100}%"
	></div>
</div>
