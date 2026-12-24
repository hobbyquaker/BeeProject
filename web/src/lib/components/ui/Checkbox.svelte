<script lang="ts">
	import { Check, Minus } from '@lucide/svelte';
	import { Checkbox as C } from 'bits-ui';
	import type { Snippet } from 'svelte';

	interface Props {
		checked?: boolean;
		indeterminate?: boolean;
		/** Text next to the box. Without it, pass `aria-label`. */
		label?: string;
		description?: string;
		disabled?: boolean;
		name?: string;
		onchange?: (checked: boolean) => void;
		'aria-label'?: string;
		class?: string;
		children?: Snippet;
	}
	const uid = $props.id();
	let {
		checked = $bindable(false),
		indeterminate = $bindable(false),
		label,
		description,
		disabled = false,
		name,
		onchange,
		'aria-label': ariaLabel,
		class: className = '',
		children: labelContent
	}: Props = $props();
</script>

<div class="flex items-start gap-2.5 {className}">
	<span class="flex h-5 items-center">
		<C.Root
			id={uid}
			bind:checked
			bind:indeterminate
			{disabled}
			{name}
			onCheckedChange={(v) => onchange?.(v)}
			aria-label={ariaLabel}
			class="relative inline-flex size-4 shrink-0 items-center justify-center rounded-[0.3125rem] border border-line-strong bg-surface text-on-accent shadow-xs transition-colors duration-100 before:absolute before:-inset-2.5 disabled:opacity-50 data-[state=checked]:border-accent data-[state=checked]:bg-accent data-[state=indeterminate]:border-accent data-[state=indeterminate]:bg-accent touch:size-5"
		>
			{#snippet children({ checked: on, indeterminate: mixed })}
				{#if mixed}
					<Minus size={12} strokeWidth={3} aria-hidden="true" />
				{:else if on}
					<Check size={12} strokeWidth={3.2} aria-hidden="true" class="animate-pop-in" />
				{/if}
			{/snippet}
		</C.Root>
	</span>
	{#if label || labelContent}
		<label for={uid} class="min-w-0 text-sm leading-5 {disabled ? 'opacity-55' : ''}">
			{#if labelContent}{@render labelContent()}{:else}{label}{/if}
			{#if description}
				<span class="block text-xs leading-5 text-muted">{description}</span>
			{/if}
		</label>
	{/if}
</div>
