<script lang="ts" generics="T extends string">
	/**
	 * One choice out of several inside a Menu: <MenuRadioGroup bind:value options={[…]} label="Theme" />.
	 * `closeOnSelect` closes the menu with the choice; `item` draws a row in its own way.
	 */
	import { Check } from '@lucide/svelte';
	import { DropdownMenu as M } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import type { IconComponent } from './types';

	interface Option {
		value: T;
		label: string;
		icon?: IconComponent;
	}
	interface Props {
		value: T;
		options: readonly Option[];
		label?: string;
		closeOnSelect?: boolean;
		item?: Snippet<[Option]>;
		onchange?: (value: T) => void;
	}
	let {
		value = $bindable(),
		options,
		label,
		closeOnSelect = false,
		item,
		onchange
	}: Props = $props();
</script>

<M.RadioGroup
	{value}
	onValueChange={(v) => {
		value = v as T;
		onchange?.(v as T);
	}}
>
	{#if label}
		<M.GroupHeading class="px-2 pt-2 pb-1 text-xs font-medium text-subtle select-none">
			{label}
		</M.GroupHeading>
	{/if}
	{#each options as opt (opt.value)}
		<M.RadioItem value={opt.value} {closeOnSelect} class="bee-menu-item">
			{#snippet children({ checked })}
				{#if item}
					<span class="flex min-w-0 flex-1 items-center gap-2.5">{@render item(opt)}</span>
				{:else if opt.icon}
					{const Icon = $derived(opt.icon)}
					<Icon size={16} class="shrink-0 text-muted" strokeWidth={1.9} aria-hidden="true" />
				{/if}
				{#if !item}<span class="flex-1">{opt.label}</span>{/if}
				{#if checked}
					<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
				{/if}
			{/snippet}
		</M.RadioItem>
	{/each}
</M.RadioGroup>
