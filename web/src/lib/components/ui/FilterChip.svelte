<script lang="ts">
	/**
	 * A filter in a Toolbar: on or off, or the trigger of a filter menu (then with a count).
	 *
	 *   <FilterChip active={mine} icon={UserRound} onclick={…}>Mine</FilterChip>
	 */
	import type { Snippet } from 'svelte';
	import type { HTMLButtonAttributes } from 'svelte/elements';
	import { buttonClass } from './Button.svelte';
	import CountBadge from './CountBadge.svelte';
	import type { IconComponent } from './types';

	type Props = {
		active: boolean;
		icon?: IconComponent;
		iconRight?: IconComponent;
		/** How many values are chosen (menus). */
		count?: number;
		/** A toggle announces its state; a menu trigger does not. */
		toggle?: boolean;
		children: Snippet;
	} & Omit<HTMLButtonAttributes, 'children' | 'class'>;
	let {
		active,
		icon: Icon,
		iconRight: IconRight,
		count = 0,
		toggle = true,
		children,
		...rest
	}: Props = $props();
</script>

<button
	type="button"
	aria-pressed={toggle ? active : undefined}
	class="{buttonClass('secondary', 'md')} !gap-1.5 !px-3 {active
		? '!border-accent/60 !bg-accent-soft !text-accent-text'
		: '!font-normal text-muted'}"
	{...rest}
>
	{#if Icon}<Icon size={15} strokeWidth={2} aria-hidden="true" class="-ml-0.5 shrink-0" />{/if}
	{@render children()}
	<CountBadge {count} class="-mr-0.5" />
	{#if IconRight}
		<IconRight size={15} strokeWidth={2} aria-hidden="true" class="-mr-1 shrink-0 opacity-70" />
	{/if}
</button>
