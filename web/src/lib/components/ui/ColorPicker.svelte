<script lang="ts">
	/**
	 * Pick a colour (labels, statuses): a round button that opens the swatches, with a free
	 * choice at the end. `onchange` gets `#rrggbb`.
	 *
	 *   <ColorPicker label="Colour" value={label.color} onchange={(c) => save(c)} />
	 *
	 * An `icon` snippet replaces the dot in the button (a StatusDot, for example).
	 */
	import { Check, Pipette } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { SWATCHES } from '$lib/utils/color';
	import Popover from './Popover.svelte';

	interface Props {
		value: string;
		/** Accessible name of the button and the panel. */
		label: string;
		swatches?: readonly string[];
		disabled?: boolean;
		icon?: Snippet;
		onchange?: (color: string) => void;
		class?: string;
	}
	let {
		value = $bindable(),
		label,
		swatches = SWATCHES,
		disabled = false,
		icon,
		onchange,
		class: className = ''
	}: Props = $props();

	let open = $state(false);
	const custom = $derived(!swatches.some((c) => c.toLowerCase() === value.toLowerCase()));

	function pick(color: string) {
		open = false;
		if (color.toLowerCase() === value.toLowerCase()) return;
		value = color;
		onchange?.(color);
	}
</script>

<Popover bind:open {label} class="p-2.5">
	{#snippet trigger(props)}
		<button
			type="button"
			{...props}
			{disabled}
			aria-label={label}
			class="inline-flex size-9 shrink-0 items-center justify-center rounded-md transition-colors hover:bg-hover disabled:pointer-events-none data-[state=open]:bg-hover touch:size-11 {className}"
		>
			{#if icon}
				{@render icon()}
			{:else}
				<span
					class="size-4 rounded-full shadow-[inset_0_0_0_1px_oklch(0_0_0/0.12)]"
					style="background-color: {value}"
				></span>
			{/if}
		</button>
	{/snippet}
	<div class="grid grid-cols-6 gap-1.5">
		{#each swatches as color (color)}
			{const active = $derived(color.toLowerCase() === value.toLowerCase())}
			<button
				type="button"
				class="flex size-7 items-center justify-center rounded-full text-white shadow-[inset_0_0_0_1px_oklch(0_0_0/0.12)] transition-transform hover:scale-110 touch:size-10"
				style="background-color: {color}"
				aria-label={color}
				aria-pressed={active}
				onclick={() => pick(color)}
			>
				{#if active}<Check size={15} strokeWidth={3} aria-hidden="true" />{/if}
			</button>
		{/each}
	</div>
	<label
		class="mt-2.5 flex h-8 items-center gap-2 rounded-md px-1.5 text-[0.8125rem] text-muted transition-colors focus-within:ring-2 focus-within:ring-ring hover:bg-hover hover:text-fg touch:h-11"
	>
		{#if custom}
			<span class="size-4 rounded-full" style="background-color: {value}"></span>
		{:else}
			<Pipette size={15} aria-hidden="true" />
		{/if}
		{t('color.custom')}
		<input
			type="color"
			class="sr-only"
			{value}
			onchange={(e) => pick(e.currentTarget.value.toLowerCase())}
		/>
	</label>
</Popover>
