<script lang="ts">
	import type { Snippet } from 'svelte';
	import { tintStyle } from '$lib/utils/color';
	import type { IconComponent, Tone } from './types';

	interface Props {
		tone?: Tone;
		/** A custom colour (labels, statuses) instead of a tone; any CSS colour. */
		color?: string;
		icon?: IconComponent;
		/** A coloured dot before the text. */
		dot?: boolean;
		size?: 'sm' | 'md';
		class?: string;
		children: Snippet;
	}
	let {
		tone = 'neutral',
		color,
		icon: Icon,
		dot = false,
		size = 'md',
		class: className = '',
		children
	}: Props = $props();

	const tones: Record<Tone, string> = {
		neutral: 'bg-sunken text-muted border-line',
		accent: 'bg-accent-soft text-accent-text border-transparent',
		success: 'bg-success-soft text-success-text border-transparent',
		warning: 'bg-warning-soft text-warning-text border-transparent',
		danger: 'bg-danger-soft text-danger-text border-transparent',
		info: 'bg-info-soft text-info-text border-transparent'
	};
</script>

<span
	class="inline-flex max-w-full shrink-0 items-center gap-1 rounded-full border font-medium whitespace-nowrap
	{size === 'sm' ? 'h-[1.125rem] px-1.5 text-[0.6875rem]' : 'h-[1.375rem] px-2 text-xs'}
	{color ? '' : tones[tone]} {className}"
	style={color ? tintStyle(color) : undefined}
>
	{#if dot}
		<span class="size-1.5 shrink-0 rounded-full bg-current opacity-80" aria-hidden="true"></span>
	{/if}
	{#if Icon}
		<Icon size={size === 'sm' ? 10 : 12} strokeWidth={2.2} aria-hidden="true" class="shrink-0" />
	{/if}
	<span class="truncate">{@render children()}</span>
</span>
