<script lang="ts">
	/** One line of a list of facts (`dl`): what it is, and how it is. */
	import type { Snippet } from 'svelte';

	interface Props {
		term: string;
		hint?: string;
		children: Snippet;
	}
	let { term, hint, children }: Props = $props();
</script>

<div class="flex flex-col gap-x-8 gap-y-0.5 px-4 py-3 sm:flex-row sm:px-5">
	<dt class="shrink-0 text-sm leading-6 text-muted sm:w-56">
		{term}
		{#if hint}<span class="block text-xs leading-4 text-subtle">{hint}</span>{/if}
	</dt>
	<dd class="min-w-0 flex-1 text-sm leading-6 break-words text-fg">{@render children()}</dd>
</div>
