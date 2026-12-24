<script lang="ts">
	/** One topic of the settings: a heading with a sentence, then its panel. */
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		description?: string;
		children: Snippet;
	}
	let { title, description, children }: Props = $props();
	const id = $props.id();
</script>

<section aria-labelledby={id} class="flex flex-col gap-3.5">
	<div>
		<h2 {id} class="text-base leading-6 font-semibold text-fg">{title}</h2>
		{#if description}
			<p class="mt-0.5 max-w-2xl text-sm text-pretty text-muted">{description}</p>
		{/if}
	</div>
	{@render children()}
</section>
