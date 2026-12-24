<script lang="ts">
	import '../app.css';
	import type { Snippet } from 'svelte';
	import { ConfirmHost, Toaster } from '$lib/components/ui';

	let { children }: { children: Snippet } = $props();
</script>

<svelte:head>
	<title>BeeProject</title>
</svelte:head>

{@render children()}
<Toaster />
<ConfirmHost />
