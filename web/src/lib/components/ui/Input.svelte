<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLInputAttributes } from 'svelte/elements';
	import Field from './Field.svelte';
	import type { IconComponent, Size } from './types';

	type Props = {
		value?: string | number | null;
		label?: string;
		hint?: string;
		error?: string | null;
		optional?: boolean;
		/** A lucide icon inside the field, on the left. */
		icon?: IconComponent;
		/** Content inside the field on the right (a unit, a clear button, a shortcut). */
		trailing?: Snippet;
		size?: Size;
		ref?: HTMLInputElement | null;
		class?: string;
		/** Classes for the input element itself. */
		inputClass?: string;
	} & Omit<HTMLInputAttributes, 'size' | 'class' | 'value'>;

	const uid = $props.id();
	let {
		value = $bindable(''),
		label,
		hint,
		error,
		optional,
		icon: Icon,
		trailing,
		size = 'md',
		ref = $bindable(null),
		class: className = '',
		inputClass = '',
		id = uid,
		type = 'text',
		...rest
	}: Props = $props();

	const sizes = {
		sm: 'h-7 text-[0.8125rem] touch:h-10 touch:text-base',
		md: 'h-9 text-sm touch:h-11 touch:text-base',
		lg: 'h-11 text-[0.9375rem] touch:h-12 touch:text-base'
	};
</script>

<Field for={id ?? uid} {label} {hint} {error} {optional} class={className}>
	<div class="relative">
		{#if Icon}
			<Icon
				size={size === 'sm' ? 14 : 16}
				class="pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2 text-subtle"
				aria-hidden="true"
			/>
		{/if}
		<input
			bind:this={ref}
			bind:value
			{id}
			{type}
			class="bee-control {sizes[size]} {Icon ? 'pl-8' : 'pl-3'} {trailing
				? 'pr-9'
				: 'pr-3'} {inputClass}"
			aria-invalid={error ? 'true' : undefined}
			aria-describedby={error || hint ? `${id}-msg` : undefined}
			{...rest}
		/>
		{#if trailing}
			<div class="absolute top-1/2 right-2 flex -translate-y-1/2 items-center text-subtle">
				{@render trailing()}
			</div>
		{/if}
	</div>
</Field>
