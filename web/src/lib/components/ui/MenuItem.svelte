<script lang="ts">
	import { DropdownMenu as M } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import Kbd from './Kbd.svelte';
	import type { IconComponent } from './types';

	interface Props {
		icon?: IconComponent;
		/** Makes the row a link. */
		href?: string;
		/** The link leads out of the app: a new tab. */
		external?: boolean;
		danger?: boolean;
		disabled?: boolean;
		/** Shown on the right, e.g. "G B". */
		shortcut?: string;
		/** Keep the menu open after choosing. */
		keepOpen?: boolean;
		onselect?: () => void;
		class?: string;
		children: Snippet;
	}
	let {
		icon: Icon,
		href,
		external = false,
		danger = false,
		disabled = false,
		shortcut,
		keepOpen = false,
		onselect,
		class: className = '',
		children
	}: Props = $props();
</script>

{#snippet inner()}
	{#if Icon}
		<Icon
			size={16}
			class="shrink-0 {danger ? '' : 'text-muted'}"
			strokeWidth={1.9}
			aria-hidden="true"
		/>
	{/if}
	<span class="min-w-0 flex-1 truncate">{@render children()}</span>
	{#if shortcut}<Kbd keys={shortcut} class="ml-4" />{/if}
{/snippet}

<M.Item
	{disabled}
	closeOnSelect={!keepOpen}
	onSelect={() => onselect?.()}
	class="bee-menu-item {danger
		? '!text-danger-text data-[highlighted]:!bg-danger-soft'
		: ''} {className}"
>
	{#snippet child({ props })}
		{#if href}
			<a
				{...props}
				{href}
				target={external ? '_blank' : undefined}
				rel={external ? 'noopener noreferrer' : undefined}
			>
				{@render inner()}
			</a>
		{:else}
			<div {...props}>{@render inner()}</div>
		{/if}
	{/snippet}
</M.Item>
