<script lang="ts" generics="T extends string">
	/** A few exclusive choices side by side (all / mine / nobody; weeks / months). */
	import { RadioGroup as R } from 'bits-ui';
	import type { IconComponent } from './types';

	interface Props {
		value: T;
		options: readonly { value: T; label: string; icon?: IconComponent }[];
		/** Accessible name of the group. */
		label: string;
		size?: 'sm' | 'md';
		disabled?: boolean;
		onchange?: (value: T) => void;
		class?: string;
	}
	let {
		value = $bindable(),
		options,
		label,
		size = 'md',
		disabled = false,
		onchange,
		class: className = ''
	}: Props = $props();
</script>

<R.Root
	{value}
	onValueChange={(v) => {
		value = v as T;
		onchange?.(v as T);
	}}
	{disabled}
	orientation="horizontal"
	aria-label={label}
	class="inline-flex shrink-0 items-center gap-0.5 rounded-lg bg-sunken p-0.5 data-[disabled]:opacity-50 {className}"
>
	{#each options as opt (opt.value)}
		<R.Item
			value={opt.value}
			class="inline-flex items-center gap-1.5 rounded-md font-medium whitespace-nowrap text-muted transition-[background-color,color,box-shadow] duration-150 hover:text-fg data-[state=checked]:bg-surface data-[state=checked]:text-fg data-[state=checked]:shadow-sm touch:h-10 touch:px-3.5
			{size === 'sm' ? 'h-6 px-2 text-xs' : 'h-8 px-3 text-[0.8125rem]'}"
		>
			{#if opt.icon}
				{const Icon = $derived(opt.icon)}
				<Icon size={14} strokeWidth={2} aria-hidden="true" />
			{/if}
			{opt.label}
		</R.Item>
	{/each}
</R.Root>
