<script lang="ts">
	/** All projects at once (D-41). */
	import type { Snippet } from 'svelte';
	import AllProjects from '$lib/features/all/AllProjects.svelte';

	let { children }: { children: Snippet } = $props();
</script>

<AllProjects>{@render children()}</AllProjects>
