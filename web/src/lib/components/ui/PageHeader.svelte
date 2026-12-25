<script lang="ts">
	/**
	 * The head of a view: title, an optional sentence, actions on the right and an optional
	 * row below (a Toolbar, Tabs). Every feature view starts with it, so they line up. On a phone lying on
	 * its side all of it is one line.
	 */
	import type { Snippet } from 'svelte';
	import Badge from './Badge.svelte';

	interface Props {
		title: string;
		description?: string;
		/** The title is on the screen already (the phone's bar of views): only screen readers get it. */
		named?: boolean;
		/** How much there is, in words ("10 tasks"): a small pill next to the title. */
		count?: string | null;
		/** Something else next to the title. */
		aside?: Snippet;
		actions?: Snippet;
		/** A second row: filters, tabs. */
		children?: Snippet;
		class?: string;
	}
	let {
		title,
		description,
		named = false,
		count,
		aside,
		actions,
		children,
		class: className = ''
	}: Props = $props();
</script>

<header
	class="bee-bar flex flex-col gap-3 px-4 pt-5 pb-4 sm:px-6 lg:px-8 lying:flex-row lying:items-center lying:gap-2 lying:px-3! lying:pt-1! lying:pb-1! {className}"
>
	{#if named}<h1 class="sr-only">{title}</h1>{/if}
	<div
		class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 lying:min-w-0 lying:flex-nowrap {!named
			? 'lying:flex-1'
			: actions
				? 'lying:order-last lying:ml-auto'
				: 'hidden'}"
	>
		<div class="min-w-0 {named ? 'hidden' : ''}">
			<div class="flex items-center gap-2.5">
				<h1 class="truncate text-xl leading-7 font-semibold tracking-tight text-fg lying:text-base">
					{title}
				</h1>
				{#if count}<Badge class="tabular">{count}</Badge>{/if}
				{@render aside?.()}
			</div>
			{#if description}<p class="mt-0.5 text-sm text-muted lying:hidden">{description}</p>{/if}
		</div>
		{#if actions}<div class="flex shrink-0 items-center gap-2">{@render actions()}</div>{/if}
	</div>
	{@render children?.()}
</header>
