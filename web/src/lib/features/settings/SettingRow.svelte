<script lang="ts">
	/** One setting: what it is on the left, the control on the right; below each other when narrow. */
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		hint?: string;
		/** The id of the control, so the title is its label. */
		for?: string;
		/** Below the hint: a consequence, a way out. */
		more?: Snippet;
		dimmed?: boolean;
		children: Snippet;
	}
	let { title, hint, for: htmlFor, more, dimmed = false, children }: Props = $props();
</script>

<div
	class="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-start sm:justify-between sm:gap-8 sm:px-5"
>
	<div class="min-w-0 sm:pt-1 {dimmed ? 'opacity-55' : ''}">
		{#if htmlFor}
			<label for={htmlFor} class="text-sm leading-5 font-medium text-fg">{title}</label>
		{:else}
			<p class="text-sm leading-5 font-medium text-fg">{title}</p>
		{/if}
		{#if hint}<p class="mt-0.5 text-[0.8125rem] leading-5 text-pretty text-muted">{hint}</p>{/if}
		{@render more?.()}
	</div>
	<div class="shrink-0 sm:w-72">{@render children()}</div>
</div>
