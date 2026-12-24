<script lang="ts">
	/** One section of the component page, rendered side by side in the light and the dark theme. */
	import type { Snippet } from 'svelte';

	let { title, note, children }: { title: string; note?: string; children: Snippet } = $props();
</script>

<section class="flex flex-col gap-3">
	<div>
		<h2 class="text-base font-semibold text-fg">{title}</h2>
		{#if note}<p class="text-sm text-muted">{note}</p>{/if}
	</div>
	<div class="grid gap-4 xl:grid-cols-2">
		{#each ['light', 'dark'] as const as mode (mode)}
			<div
				data-theme={mode}
				class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-4 rounded-xl border border-line bg-canvas p-5 text-fg"
			>
				{@render children()}
			</div>
		{/each}
	</div>
</section>
