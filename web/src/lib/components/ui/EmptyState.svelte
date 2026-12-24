<script lang="ts">
	/**
	 * What a view shows when there is nothing (yet, or for this filter): the bee, one sentence, one action.
	 * Every one has a button that leads on. When something went wrong use ErrorState.
	 *
	 *   <EmptyState title="No tasks yet" description="Write down the first thing to do.">
	 *     <Button variant="primary" icon={Plus}>New task</Button>
	 *   </EmptyState>
	 */
	import type { Snippet } from 'svelte';
	import type { IconComponent } from './types';

	interface Props {
		title: string;
		description?: string;
		/** A lucide icon instead of the bee. Only for ErrorState: empty means the bee. */
		icon?: IconComponent;
		size?: 'sm' | 'md';
		class?: string;
		/** Actions below the text. */
		children?: Snippet;
	}
	let {
		title,
		description,
		icon: Icon,
		size = 'md',
		class: className = '',
		children
	}: Props = $props();
</script>

<div
	class="mx-auto flex max-w-md flex-col items-center text-center {size === 'sm'
		? 'gap-2 px-4 py-6'
		: 'gap-3 px-6 py-14'} {className}"
>
	{#if Icon}
		<div
			class="mb-1 flex items-center justify-center rounded-2xl bg-sunken text-muted {size === 'sm'
				? 'size-10'
				: 'size-14'}"
		>
			<Icon size={size === 'sm' ? 20 : 26} strokeWidth={1.75} aria-hidden="true" />
		</div>
	{:else}
		<img
			src="/brand/logo.svg"
			alt=""
			class="{size === 'sm' ? 'size-14' : 'size-24'} mb-1 drop-shadow-sm select-none"
			draggable="false"
		/>
	{/if}
	<h2 class="font-semibold text-fg {size === 'sm' ? 'text-sm' : 'text-lg'}">{title}</h2>
	{#if description}
		<p class="text-pretty text-muted {size === 'sm' ? 'text-[0.8125rem]' : 'text-sm'}">
			{description}
		</p>
	{/if}
	{#if children}
		<div class="mt-3 flex flex-wrap items-center justify-center gap-2">{@render children()}</div>
	{/if}
</div>
