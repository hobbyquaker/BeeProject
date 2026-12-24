<script lang="ts">
	/** A booking's note (markdown, often with the quote as a PDF); a long one scrolls. */
	import { Markdown } from '$lib/features/markdown';

	let { note }: { note: string } = $props();
</script>

<div class="max-h-40 overflow-y-auto">
	<Markdown source={note} size="sm" class="!text-[0.8125rem] !leading-5 !text-muted" />
</div>
