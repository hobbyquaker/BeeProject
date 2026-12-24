<script lang="ts">
	/** A row inside a Menu that toggles (filters): <MenuCheckItem bind:checked>Blocked</MenuCheckItem>. */
	import { Check } from '@lucide/svelte';
	import { DropdownMenu as M } from 'bits-ui';
	import type { Snippet } from 'svelte';

	interface Props {
		checked?: boolean;
		disabled?: boolean;
		onchange?: (checked: boolean) => void;
		children: Snippet;
	}
	let { checked = $bindable(false), disabled = false, onchange, children: label }: Props = $props();
</script>

<M.CheckboxItem
	bind:checked
	{disabled}
	closeOnSelect={false}
	onCheckedChange={(v) => onchange?.(v)}
	class="bee-menu-item"
>
	{#snippet children({ checked: on })}
		<span
			class="flex size-4 shrink-0 items-center justify-center rounded-[0.3125rem] border border-line-strong {on
				? 'border-accent bg-accent text-on-accent'
				: 'bg-surface'}"
		>
			{#if on}<Check size={12} strokeWidth={3.2} aria-hidden="true" />{/if}
		</span>
		<span class="min-w-0 flex-1 truncate">{@render label()}</span>
	{/snippet}
</M.CheckboxItem>
