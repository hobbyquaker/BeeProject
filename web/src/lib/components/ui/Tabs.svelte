<script lang="ts" module>
	import type { IconComponent } from './types';

	export interface TabItem<T extends string = string> {
		value: T;
		label: string;
		icon?: IconComponent;
		/** A number next to the label. */
		count?: number;
		disabled?: boolean;
	}
</script>

<script lang="ts" generics="T extends string">
	/**
	 * Tabs: <Tabs bind:value tabs={[{ value: 'open', label: 'Open' }, …]}> <TabPanel value="open">…</TabPanel> </Tabs>.
	 * Without children it is only the tab row (when the content switches on `value` elsewhere).
	 */
	import { Tabs as T_ } from 'bits-ui';
	import type { Snippet } from 'svelte';

	interface Props {
		value: T;
		tabs: readonly TabItem<T>[];
		onchange?: (value: T) => void;
		/** Accessible name of the tab row. */
		label?: string;
		class?: string;
		listClass?: string;
		children?: Snippet;
	}
	let {
		value = $bindable(),
		tabs,
		onchange,
		label,
		class: className = '',
		listClass = '',
		children
	}: Props = $props();

	// On a narrow screen the row scrolls: keep the open tab in sight.
	let list = $state<HTMLElement | null>(null);
	$effect(() => {
		const i = tabs.findIndex((tab) => tab.value === value);
		list?.children[i]?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
	});
</script>

<T_.Root
	{value}
	onValueChange={(v) => {
		value = v as T;
		onchange?.(v as T);
	}}
	class={className}
>
	<T_.List
		bind:ref={list}
		aria-label={label}
		class="flex [scrollbar-width:none] gap-1 overflow-x-auto shadow-[inset_0_-1px_0_var(--line)] {listClass}"
	>
		{#each tabs as tab (tab.value)}
			<T_.Trigger
				value={tab.value}
				disabled={tab.disabled}
				class="relative inline-flex h-9 shrink-0 items-center gap-2 rounded-t-md border-b-2 border-transparent px-2.5 text-sm font-medium whitespace-nowrap text-muted transition-colors hover:text-fg disabled:opacity-50 data-[state=active]:border-accent data-[state=active]:text-fg touch:h-11"
			>
				{#if tab.icon}
					{const Icon = $derived(tab.icon)}
					<Icon size={16} strokeWidth={1.9} aria-hidden="true" />
				{/if}
				{tab.label}
				{#if tab.count !== undefined}
					<span
						class="rounded-full bg-sunken px-1.5 text-[0.6875rem] leading-[1.125rem] font-medium text-muted tabular"
					>
						{tab.count}
					</span>
				{/if}
			</T_.Trigger>
		{/each}
	</T_.List>
	{@render children?.()}
</T_.Root>
