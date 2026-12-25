<script lang="ts">
	/**
	 * The row of filters and switches above a view: search, FilterChip, Select, Menu buttons, Switch, all at
	 * their normal size (36 px), so the rows of all views are one height. `end` stands on the right.
	 *
	 *   <Toolbar label="Filter tasks">
	 *     <Input type="search" icon={Search} class="w-52 phone:w-full" … />
	 *     <FilterChip …>Mine</FilterChip>
	 *     {#snippet end()}<SegmentedControl … />{/snippet}
	 *   </Toolbar>
	 */
	import type { Snippet } from 'svelte';

	interface Props {
		/** Makes the row a search landmark with this name. */
		label?: string;
		end?: Snippet;
		class?: string;
		children: Snippet;
	}
	let { label, end, class: className = '', children }: Props = $props();
</script>

<div
	class="flex min-h-9 flex-wrap items-center gap-2 lying:min-w-0 lying:flex-1 lying:flex-nowrap lying:gap-1.5 {className}"
	role={label ? 'search' : undefined}
	aria-label={label}
>
	{@render children()}
	{#if end}
		<div
			class="ml-auto flex max-w-full min-w-0 items-center gap-2 phone:w-full phone:justify-between lying:w-auto lying:gap-1.5"
		>
			{@render end()}
		</div>
	{/if}
</div>
