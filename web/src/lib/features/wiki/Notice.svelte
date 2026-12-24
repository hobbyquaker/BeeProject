<script lang="ts">
	/** A quiet message above a text, with what one can do about it. */
	import type { Snippet } from 'svelte';

	interface Props {
		tone?: 'accent' | 'warning';
		children: Snippet;
		actions?: Snippet;
	}
	let { tone = 'accent', children, actions }: Props = $props();
</script>

<div
	class="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-lg py-2 pr-2 pl-3.5 text-sm {tone ===
	'warning'
		? 'bg-warning-soft text-warning-text'
		: 'bg-accent-soft text-fg'}"
	role="status"
>
	<div class="min-w-0 flex-1 basis-60 py-0.5">{@render children()}</div>
	{#if actions}<div class="flex gap-1">{@render actions()}</div>{/if}
</div>
