<script lang="ts">
	import '../app.css';
	import { onMount, type Snippet } from 'svelte';
	import { ConfirmHost, Toaster } from '$lib/components/ui';
	import { followNotifications } from '$lib/features/push/open';

	let { children }: { children: Snippet } = $props();

	onMount(followNotifications);
</script>

<svelte:head>
	<title>BeeProject</title>
</svelte:head>

{@render children()}
<Toaster />
<ConfirmHost />
