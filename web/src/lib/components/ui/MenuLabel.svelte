<script lang="ts">
	import type { Snippet } from 'svelte';
	let { children }: { children: Snippet } = $props();
</script>

<div class="px-2 pt-2 pb-1 text-xs font-medium text-subtle select-none">
	{@render children()}
</div>
