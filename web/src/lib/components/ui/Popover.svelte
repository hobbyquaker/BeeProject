<script lang="ts">
	/**
	 * A floating panel for anything richer than a menu (pickers, filters, the notification list).
	 *
	 *   <Popover>
	 *     {#snippet trigger(props)}<Button {...props}>Filter</Button>{/snippet}
	 *     …content…
	 *   </Popover>
	 */
	import { Popover as P } from 'bits-ui';
	import type { Snippet } from 'svelte';

	interface Props {
		open?: boolean;
		trigger: Snippet<[Record<string, unknown>]>;
		align?: 'start' | 'center' | 'end';
		side?: 'top' | 'bottom' | 'left' | 'right';
		/** Accessible name of the panel. */
		label?: string;
		class?: string;
		/** Prevent it to keep the focus from going back to the trigger. */
		onCloseAutoFocus?: (e: Event) => void;
		children: Snippet;
	}
	let {
		open = $bindable(false),
		trigger,
		align = 'start',
		side = 'bottom',
		label,
		class: className = '',
		onCloseAutoFocus,
		children
	}: Props = $props();
</script>

<P.Root bind:open>
	<P.Trigger>
		{#snippet child({ props })}
			{@render trigger(props)}
		{/snippet}
	</P.Trigger>
	<P.Portal>
		<P.Content
			{align}
			{side}
			sideOffset={6}
			collisionPadding={8}
			aria-label={label}
			{onCloseAutoFocus}
			class="bee-popover z-50 max-h-[var(--bits-popover-content-available-height)] max-w-[calc(100vw-1rem)] overflow-y-auto {className}"
		>
			{@render children()}
		</P.Content>
	</P.Portal>
</P.Root>
