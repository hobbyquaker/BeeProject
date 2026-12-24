<script lang="ts">
	/** `/wiki/haus/heizung`, with `?edit` and `?history`. */
	import { page } from '$app/state';
	import WikiPageView from '$lib/features/wiki/WikiPageView.svelte';
</script>

<WikiPageView path={(page.params.path ?? '').replace(/\/+$/, '')} />
