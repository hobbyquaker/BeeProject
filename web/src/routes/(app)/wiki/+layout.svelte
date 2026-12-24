<script lang="ts">
	import type { Snippet } from 'svelte';
	import WikiFrame from '$lib/features/wiki/WikiFrame.svelte';

	let { children }: { children: Snippet } = $props();
</script>

<WikiFrame>{@render children()}</WikiFrame>
