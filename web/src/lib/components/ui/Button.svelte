<script lang="ts" module>
	export type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';

	const base =
		'relative inline-flex shrink-0 items-center justify-center gap-2 rounded-md font-medium whitespace-nowrap select-none ' +
		'transition-[background-color,border-color,color,box-shadow,transform] duration-150 ' +
		'active:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 aria-disabled:pointer-events-none aria-disabled:opacity-50';

	export const buttonVariants: Record<ButtonVariant, string> = {
		primary:
			'bg-accent text-on-accent font-semibold shadow-xs hover:bg-accent-hover data-[state=open]:bg-accent-hover',
		secondary:
			'border border-line-strong bg-surface text-fg shadow-xs hover:bg-sunken data-[state=open]:bg-sunken',
		ghost:
			'text-muted hover:bg-hover hover:text-fg data-[state=open]:bg-hover data-[state=open]:text-fg',
		danger: 'bg-danger font-semibold text-white shadow-xs hover:bg-danger-hover'
	};

	export const buttonSizes = {
		sm: 'h-7 px-2.5 text-[0.8125rem] touch:h-10 touch:px-3.5',
		md: 'h-9 px-3.5 text-sm touch:h-11 touch:px-4',
		lg: 'h-11 px-5 text-[0.9375rem] touch:h-12'
	};

	export function buttonClass(variant: ButtonVariant, size: 'sm' | 'md' | 'lg'): string {
		return `${base} ${buttonVariants[variant]} ${buttonSizes[size]}`;
	}
</script>

<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { HTMLAnchorAttributes, HTMLButtonAttributes } from 'svelte/elements';
	import Spinner from './Spinner.svelte';
	import type { IconComponent, Size } from './types';

	type Props = {
		variant?: ButtonVariant;
		size?: Size;
		/** A lucide icon before the label. */
		icon?: IconComponent;
		iconRight?: IconComponent;
		/** Shows a spinner and blocks clicks. */
		loading?: boolean;
		/** Renders a link that looks like a button. */
		href?: string;
		/** Full width. */
		block?: boolean;
		ref?: HTMLElement | null;
		class?: string;
		children?: Snippet;
	} & Omit<HTMLButtonAttributes, 'class' | 'children'> &
		Pick<HTMLAnchorAttributes, 'target' | 'rel' | 'download'>;

	let {
		variant = 'secondary',
		size = 'md',
		icon: Icon,
		iconRight: IconRight,
		loading = false,
		href,
		block = false,
		ref = $bindable(null),
		class: className = '',
		children,
		type = 'button',
		disabled,
		...rest
	}: Props = $props();

	const cls = $derived(`${buttonClass(variant, size)} ${block ? 'w-full' : ''} ${className}`);
	const iconSize = $derived(size === 'sm' ? 14 : 16);
</script>

{#snippet content()}
	{#if loading}
		<Spinner size={iconSize} label={null} />
	{:else if Icon}
		<Icon size={iconSize} strokeWidth={2} aria-hidden="true" class="-ml-0.5 shrink-0" />
	{/if}
	{@render children?.()}
	{#if IconRight}
		<IconRight size={iconSize} strokeWidth={2} aria-hidden="true" class="-mr-0.5 shrink-0" />
	{/if}
{/snippet}

{#if href && !disabled}
	<a bind:this={ref} {href} class={cls} {...rest as HTMLAnchorAttributes}>
		{@render content()}
	</a>
{:else}
	<button
		bind:this={ref}
		{type}
		class={cls}
		disabled={disabled || loading}
		aria-busy={loading || undefined}
		{...rest}
	>
		{@render content()}
	</button>
{/if}
