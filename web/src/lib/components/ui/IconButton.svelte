<script lang="ts">
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import { buttonVariants, type ButtonVariant } from './Button.svelte';
	import Spinner from './Spinner.svelte';
	import Tooltip from './Tooltip.svelte';
	import type { IconComponent, Size } from './types';

	type Props = {
		icon: IconComponent;
		/** Required: the accessible name, also shown as the tooltip. */
		label: string;
		/** A keyboard shortcut shown in the tooltip, e.g. "G B". */
		shortcut?: string;
		variant?: ButtonVariant;
		size?: Size;
		loading?: boolean;
		href?: string;
		/** Set to false when a tooltip would be in the way. */
		tooltip?: boolean;
		tooltipSide?: 'top' | 'bottom' | 'left' | 'right';
		ref?: HTMLElement | null;
		class?: string;
	} & Omit<HTMLButtonAttributes, 'class' | 'children' | 'aria-label'> &
		Pick<HTMLAnchorAttributes, 'target' | 'rel'>;

	let {
		icon: Icon,
		label,
		shortcut,
		variant = 'ghost',
		size = 'md',
		loading = false,
		href,
		tooltip = true,
		tooltipSide = 'bottom',
		ref = $bindable(null),
		class: className = '',
		type = 'button',
		disabled,
		...rest
	}: Props = $props();

	const sizes = {
		sm: 'size-7 touch:size-10',
		md: 'size-9 touch:size-11',
		lg: 'size-11 touch:size-12'
	};
	const cls = $derived(
		'relative inline-flex shrink-0 items-center justify-center rounded-md transition-[background-color,color,transform] duration-150 ' +
			'active:scale-95 disabled:pointer-events-none disabled:opacity-50 ' +
			`${buttonVariants[variant]} ${sizes[size]} ${className}`
	);
	const iconSize = $derived(size === 'sm' ? 15 : size === 'lg' ? 20 : 18);
</script>

<Tooltip text={label} {shortcut} side={tooltipSide} disabled={!tooltip}>
	{#if href && !disabled}
		<a bind:this={ref} {href} class={cls} aria-label={label} {...rest as HTMLAnchorAttributes}>
			<Icon size={iconSize} strokeWidth={1.9} aria-hidden="true" />
		</a>
	{:else}
		<button
			bind:this={ref}
			{type}
			class={cls}
			aria-label={label}
			disabled={disabled || loading}
			{...rest}
		>
			{#if loading}
				<Spinner size={iconSize} label={null} />
			{:else}
				<Icon size={iconSize} strokeWidth={1.9} aria-hidden="true" />
			{/if}
		</button>
	{/if}
</Tooltip>
