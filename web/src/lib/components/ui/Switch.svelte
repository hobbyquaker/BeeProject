<script lang="ts">
	import { Switch as S } from 'bits-ui';

	interface Props {
		checked?: boolean;
		label?: string;
		description?: string;
		disabled?: boolean;
		name?: string;
		onchange?: (checked: boolean) => void;
		'aria-label'?: string;
		class?: string;
	}
	const uid = $props.id();
	let {
		checked = $bindable(false),
		label,
		description,
		disabled = false,
		name,
		onchange,
		'aria-label': ariaLabel,
		class: className = ''
	}: Props = $props();
</script>

<div class="flex items-start gap-2.5 {className}">
	<S.Root
		id={uid}
		bind:checked
		{disabled}
		{name}
		onCheckedChange={(v) => onchange?.(v)}
		aria-label={ariaLabel}
		class="relative inline-flex h-5 w-9 shrink-0 items-center rounded-full bg-line-strong transition-colors duration-150 before:absolute before:-inset-2 disabled:opacity-50 data-[state=checked]:bg-accent"
	>
		<S.Thumb
			class="pointer-events-none block size-4 translate-x-0.5 rounded-full bg-white shadow-sm transition-transform duration-150 ease-out data-[state=checked]:translate-x-[1.125rem]"
		/>
	</S.Root>
	{#if label}
		<label for={uid} class="min-w-0 text-sm leading-5 {disabled ? 'opacity-55' : ''}">
			{label}
			{#if description}
				<span class="block text-xs leading-5 text-muted">{description}</span>
			{/if}
		</label>
	{/if}
</div>
