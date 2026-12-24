<script lang="ts">
	/** `/wiki`: the overview, and with `?new` the form for a new page. */
	import { page } from '$app/state';
	import NewPage from '$lib/features/wiki/NewPage.svelte';
	import WikiHome from '$lib/features/wiki/WikiHome.svelte';
</script>

{#if page.url.searchParams.has('new')}<NewPage />{:else}<WikiHome />{/if}
