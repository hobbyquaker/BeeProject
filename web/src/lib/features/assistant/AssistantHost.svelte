<script lang="ts">
	/**
	 * Mounted once by each frame. The panel and everything in it is fetched when it is first opened.
	 * A step back closes it where it covers the page. `area`: the phone frame, which mounts it only while
	 * it is open; there the history itself knows (`assistant.asArea`).
	 */
	import { afterNavigate, beforeNavigate } from '$app/navigation';
	import { assistant } from './assistant.svelte';

	let { full = false, area = false }: { full?: boolean; area?: boolean } = $props();

	// The phone's "back" closes what covers the page and leaves the page where it is.
	beforeNavigate((nav) => {
		if (!full || !assistant.open || nav.type !== 'popstate') return;
		nav.cancel();
		assistant.hide();
	});
	// Over the whole screen it is a place of its own: going somewhere leaves it.
	afterNavigate((nav) => {
		if (full && nav.type !== 'enter') assistant.hide();
	});
</script>

{#if assistant.open}
	{#await import('./AssistantPanel.svelte') then { default: Panel }}
		<Panel {full} {area} />
	{/await}
{/if}
