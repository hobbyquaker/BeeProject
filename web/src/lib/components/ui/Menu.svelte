<script lang="ts">
	/**
	 * A dropdown menu.
	 *
	 *   <Menu>
	 *     {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label="More" />{/snippet}
	 *     <MenuItem icon={Pencil} onselect={edit}>Edit</MenuItem>
	 *     <MenuSeparator />
	 *     <MenuItem icon={Trash2} danger onselect={remove}>Delete</MenuItem>
	 *   </Menu>
	 */
	import { DropdownMenu as M } from 'bits-ui';
	import type { Snippet } from 'svelte';

	interface Props {
		open?: boolean;
		/** Spread the props onto the element that opens the menu. */
		trigger: Snippet<[Record<string, unknown>]>;
		align?: 'start' | 'center' | 'end';
		side?: 'top' | 'bottom' | 'left' | 'right';
		class?: string;
		children: Snippet;
	}
	let {
		open = $bindable(false),
		trigger,
		align = 'start',
		side = 'bottom',
		class: className = '',
		children
	}: Props = $props();
</script>

<M.Root bind:open>
	<M.Trigger>
		{#snippet child({ props })}
			{@render trigger(props)}
		{/snippet}
	</M.Trigger>
	<M.Portal>
		<M.Content
			{align}
			{side}
			sideOffset={6}
			collisionPadding={8}
			class="bee-popover z-50 max-h-[var(--bits-dropdown-menu-content-available-height)] min-w-48 overflow-y-auto p-1 {className}"
		>
			{@render children()}
		</M.Content>
	</M.Portal>
</M.Root>
