<script lang="ts">
	/** A surface with a border: the base of cards, list groups and panels. */
	import type { Snippet } from 'svelte';
	import type { HTMLAttributes } from 'svelte/elements';

	type Props = {
		/** Makes the card a link with a hover lift. */
		href?: string;
		/** Hover lift without being a link (the whole card is clickable some other way). */
		interactive?: boolean;
		padding?: 'none' | 'sm' | 'md' | 'lg';
		class?: string;
		children: Snippet;
	} & Omit<HTMLAttributes<HTMLElement>, 'class'>;

	let {
		href,
		interactive = false,
		padding = 'md',
		class: className = '',
		children,
		...rest
	}: Props = $props();

	const pads = { none: '', sm: 'p-3', md: 'p-4 sm:p-5', lg: 'p-6 sm:p-8' };
	const cls = $derived(
		`bg-surface border-line block rounded-xl border shadow-xs ${pads[padding]} ` +
			(href || interactive
				? 'transition-[box-shadow,border-color,transform] duration-200 hover:border-line-strong hover:shadow-md hover:-translate-y-px '
				: '') +
			className
	);
</script>

{#if href}
	<a {href} class={cls} {...rest}>{@render children()}</a>
{:else}
	<div class={cls} {...rest}>{@render children()}</div>
{/if}
