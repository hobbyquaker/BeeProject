<script lang="ts">
	/**
	 * A status as a small ring that fills up with progress: backlog dashed, ready empty,
	 * active half, done a check. Coloured by the status's own colour or by its category.
	 */
	import type { StatusCategory } from '$lib/api';
	import { t } from '$lib/i18n/index.svelte';

	interface Props {
		category: StatusCategory;
		/** The status's own colour; defaults to the category's. */
		color?: string | null;
		/** Pixels. */
		size?: number;
		/** Accessible name (the status name); defaults to the category's. */
		label?: string;
		class?: string;
	}
	let { category, color, size = 14, label, class: className = '' }: Props = $props();

	const c = $derived(color || `var(--cat-${category})`);
</script>

<svg
	width={size}
	height={size}
	viewBox="0 0 16 16"
	fill="none"
	class="shrink-0 {className}"
	role="img"
	aria-label={label ?? t(`category.${category}`)}
>
	{#if category === 'backlog'}
		<circle cx="8" cy="8" r="6" stroke={c} stroke-width="1.75" stroke-dasharray="2.4 2.3" />
	{:else if category === 'ready'}
		<circle cx="8" cy="8" r="6" stroke={c} stroke-width="1.75" />
	{:else if category === 'active'}
		<circle cx="8" cy="8" r="6" stroke={c} stroke-width="1.75" />
		<path d="M8 4.2a3.8 3.8 0 0 1 0 7.6z" fill={c} />
	{:else}
		<circle cx="8" cy="8" r="6.9" fill={c} />
		<path
			d="M5 8.3l2.1 2.1L11.1 6"
			stroke="white"
			stroke-width="1.8"
			stroke-linecap="round"
			stroke-linejoin="round"
		/>
	{/if}
</svg>
