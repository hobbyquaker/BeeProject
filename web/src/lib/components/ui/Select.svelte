<script lang="ts" module>
	import type { IconComponent } from './types';

	export interface SelectItem<T extends string | number = string> {
		value: T;
		label: string;
		icon?: IconComponent;
		disabled?: boolean;
	}
</script>

<script lang="ts" generics="T extends string | number">
	/**
	 * A select with a styled list: <Select bind:value items={[{ value: 1, label: 'One' }]} />.
	 * Values may be strings or numbers. For custom rows pass an `item` snippet.
	 */
	import { Check, ChevronsUpDown } from '@lucide/svelte';
	import { Select as S } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import Field from './Field.svelte';
	import type { Size } from './types';

	interface Props {
		value?: T | null;
		items: readonly SelectItem<T>[];
		placeholder?: string;
		label?: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		size?: Size;
		disabled?: boolean;
		/** Name of the hidden input, for use in a form. */
		name?: string;
		/** Custom rendering of a row and of the chosen value. */
		item?: Snippet<[SelectItem<T>]>;
		onchange?: (value: T) => void;
		/** Accessible name when there is no visible label. */
		'aria-label'?: string;
		class?: string;
		triggerClass?: string;
	}

	const uid = $props.id();
	let {
		value = $bindable(null),
		items,
		placeholder = '',
		label,
		hint,
		error,
		optional,
		size = 'md',
		disabled = false,
		name,
		item,
		onchange,
		'aria-label': ariaLabel,
		class: className = '',
		triggerClass = ''
	}: Props = $props();

	const selected = $derived(items.find((i) => i.value === value));
	const sizes = {
		sm: 'h-7 text-[0.8125rem] pl-2.5 pr-2 touch:h-10',
		md: 'h-9 text-sm pl-3 pr-2.5 touch:h-11',
		lg: 'h-11 text-[0.9375rem] pl-3.5 pr-3 touch:h-12'
	};

	function pick(v: string) {
		const found = items.find((i) => String(i.value) === v);
		if (!found) return;
		value = found.value;
		onchange?.(found.value);
	}
</script>

{#snippet row(it: SelectItem<T>)}
	{#if item}
		{@render item(it)}
	{:else}
		{#if it.icon}
			{const Icon = $derived(it.icon)}
			<Icon size={16} class="shrink-0 text-muted" aria-hidden="true" />
		{/if}
		<span class="truncate">{it.label}</span>
	{/if}
{/snippet}

<Field for={uid} {label} {hint} {error} {optional} class={className}>
	<S.Root
		type="single"
		bind:value={() => (value === null || value === undefined ? '' : String(value)), pick}
		items={items.map((i) => ({ value: String(i.value), label: i.label, disabled: i.disabled }))}
		{disabled}
		{name}
	>
		<S.Trigger
			id={uid}
			class="bee-control flex items-center justify-between gap-2 text-left {sizes[
				size
			]} {triggerClass}"
			aria-label={ariaLabel}
			aria-invalid={error ? 'true' : undefined}
		>
			<span class="flex min-w-0 items-center gap-2">
				{#if selected}
					{@render row(selected)}
				{:else}
					<span class="truncate text-subtle">{placeholder}</span>
				{/if}
			</span>
			<ChevronsUpDown size={14} class="shrink-0 text-subtle" aria-hidden="true" />
		</S.Trigger>
		<S.Portal>
			<S.Content
				class="bee-popover z-50 max-h-[min(22rem,var(--bits-select-content-available-height))] w-[var(--bits-select-anchor-width)] min-w-44 overflow-y-auto p-1"
				sideOffset={6}
			>
				<S.Viewport>
					{#each items as it (it.value)}
						<S.Item
							value={String(it.value)}
							label={it.label}
							disabled={it.disabled}
							class="bee-menu-item"
						>
							{#snippet children({ selected: isSelected })}
								<span class="flex min-w-0 flex-1 items-center gap-2">{@render row(it)}</span>
								{#if isSelected}
									<Check size={15} class="shrink-0 text-accent-text" aria-hidden="true" />
								{/if}
							{/snippet}
						</S.Item>
					{/each}
				</S.Viewport>
			</S.Content>
		</S.Portal>
	</S.Root>
</Field>
