<script lang="ts">
	/** An item's note (markdown), small and quiet; a long one scrolls instead of filling the list. */
	import { Markdown } from '$lib/features/markdown';

	let { note }: { note: string } = $props();
</script>

<div class="max-h-32 overflow-y-auto">
	<Markdown source={note} size="sm" class="!text-[0.8125rem] !leading-5 !text-muted" />
</div>
