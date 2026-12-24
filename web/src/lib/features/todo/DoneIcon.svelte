<script lang="ts">
	/**
	 * The icon of the button that marks a task as done: an empty circle, as nothing is done yet. The
	 * tick shows only while the button is pointed at or pressed. The button needs `group/done`.
	 */
	import type { LucideProps } from '@lucide/svelte';

	let { size = 16, strokeWidth = 2, class: className = '' }: LucideProps = $props();
</script>

<svg
	xmlns="http://www.w3.org/2000/svg"
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	stroke="currentColor"
	stroke-width={strokeWidth}
	stroke-linecap="round"
	stroke-linejoin="round"
	class={className}
	aria-hidden="true"
>
	<circle cx="12" cy="12" r="10" />
	<path
		d="m8 12.4 2.7 2.7L16 9.6"
		class="opacity-0 transition-opacity duration-150 group-hover/done:opacity-100 group-focus-visible/done:opacity-100 group-active/done:opacity-100"
	/>
</svg>
