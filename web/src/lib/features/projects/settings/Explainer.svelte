<script lang="ts" generics="K extends string">
	/** A quiet list of terms with their meaning: the kinds of columns, the roles. */
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		intro?: string;
		items: readonly { key: K; term: string; text: string }[];
		icon?: Snippet<[K]>;
	}
	let { title, intro, items, icon }: Props = $props();
</script>

<div class="rounded-xl bg-sunken px-4 py-4 sm:px-5">
	<h3 class="text-[0.8125rem] font-semibold text-fg">{title}</h3>
	{#if intro}<p class="mt-0.5 text-[0.8125rem] text-pretty text-muted">{intro}</p>{/if}
	<dl class="mt-3 grid gap-x-8 gap-y-3 sm:grid-cols-2">
		{#each items as item (item.key)}
			<div class="flex gap-2.5">
				{#if icon}<div class="flex h-5 shrink-0 items-center">{@render icon(item.key)}</div>{/if}
				<div class="min-w-0">
					<dt class="text-[0.8125rem] leading-5 font-medium text-fg">{item.term}</dt>
					<dd class="text-[0.8125rem] leading-5 text-pretty text-muted">{item.text}</dd>
				</div>
			</div>
		{/each}
	</dl>
</div>
