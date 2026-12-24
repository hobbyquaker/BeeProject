<script lang="ts">
	/** A page in the tree with what is below it. */
	import { ChevronRight, FilePlus2 } from '@lucide/svelte';
	import { slide } from 'svelte/transition';
	import type { WikiNode } from '$lib/api';
	import { IconButton } from '$lib/components/ui';
	import type { TreeDrag } from './drag.svelte';
	import { t } from './messages';
	import type { Near } from './near';
	import PageMenu from './PageMenu.svelte';
	import { newPageHref, pageHref } from './text';
	import Self from './TreeRow.svelte';
	import { wiki } from './wiki.svelte';

	interface Props {
		node: WikiNode;
		depth?: number;
		/** Path of the open page. */
		current: string;
		drag: TreeDrag;
		nearby: Near | null;
	}
	let { node, depth = 0, current, drag, nearby }: Props = $props();

	const open = $derived(node.children.length > 0 && wiki.folds.isOpen(node.path));
	const active = $derived(node.path === current);
	/** Folded away, but the open page is in there. */
	const holds = $derived(!open && current.startsWith(node.path + '/'));
	const over = $derived(drag.over?.path === node.path ? drag.over.zone : null);
	let menu = $state(false);
	/** Its buttons are there. */
	let near = $state(false);
</script>

<li>
	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		class="group relative flex h-8 items-center rounded-lg pr-1 transition-colors duration-100 touch:h-11
		{active ? 'bg-accent-soft' : over === 'inside' ? 'bg-accent-soft' : 'hover:bg-hover'}
		{over === 'inside' ? 'ring-2 ring-accent ring-inset' : ''}
		{drag.path === node.path ? 'opacity-40' : ''}"
		style="padding-left: {depth * 0.875}rem"
		data-page={node.path}
		onpointerdown={(e) => {
			if (!(e.target as Element).closest('button')) drag.down(e, node.path, node.title);
		}}
		onclickcapture={drag.click}
		{@attach (el) => nearby?.watch(el, () => (near = true))}
	>
		{#if node.children.length}
			<button
				type="button"
				class="flex size-6 shrink-0 items-center justify-center rounded-md text-subtle transition-colors hover:bg-hover hover:text-fg touch:size-9"
				aria-expanded={open}
				aria-label={t(open ? 'nav.collapse' : 'nav.expand', { title: node.title })}
				onclick={() => wiki.folds.setOpen(node.path, !open)}
			>
				<ChevronRight
					size={14}
					strokeWidth={2.2}
					class="transition-transform duration-150 {open ? 'rotate-90' : ''}"
					aria-hidden="true"
				/>
			</button>
		{:else}
			<span
				class="flex size-6 shrink-0 items-center justify-center touch:size-9"
				aria-hidden="true"
			>
				<span class="size-1 rounded-full bg-line-strong"></span>
			</span>
		{/if}
		<a
			href={pageHref(node.path)}
			draggable="false"
			title={node.title.length > 24 ? node.title : undefined}
			aria-current={active ? 'page' : undefined}
			class="flex h-full min-w-0 flex-1 items-center rounded-md pl-1 text-sm {active || holds
				? 'font-semibold text-fg'
				: 'text-muted group-hover:text-fg'}"
		>
			<span class="truncate">{node.title}</span>
		</a>
		<div
			class="absolute inset-y-0 right-1 hidden items-center rounded-r-lg pl-1 touch:static touch:flex touch:min-w-11 {drag.path ===
			null
				? 'group-focus-within:flex group-hover:flex'
				: ''}
			{menu ? '!flex' : ''} {active
				? 'bg-[color-mix(in_oklch,var(--accent-soft),var(--canvas))] touch:bg-transparent'
				: 'bg-[color-mix(in_oklch,var(--fg)_6%,var(--canvas))] touch:bg-transparent'}"
		>
			{#if near}
				<IconButton
					icon={FilePlus2}
					size="sm"
					href={newPageHref(node.path)}
					label={t('action.newBelow', { title: node.title })}
					tooltipSide="top"
					class="!size-6 touch:hidden"
				/>
				<PageMenu
					bind:open={menu}
					path={node.path}
					title={node.title}
					size="sm"
					class="!size-6 touch:!size-10"
				/>
			{/if}
		</div>
		{#if over === 'before' || over === 'after'}
			<span
				class="pointer-events-none absolute right-1 z-10 h-0.5 rounded-full bg-accent {over ===
				'before'
					? '-top-px'
					: '-bottom-px'}"
				style="left: {(depth + (over === 'after' && open ? 1 : 0)) * 0.875 + 0.4}rem"
			>
				<span
					class="absolute -top-[3px] -left-1 size-2 rounded-full border-2 border-accent bg-canvas"
				></span>
			</span>
		{/if}
	</div>
	{#if open}
		<ul transition:slide={{ duration: 140 }}>
			{#each node.children as child (child.path)}
				<Self node={child} depth={depth + 1} {current} {drag} {nearby} />
			{/each}
		</ul>
	{/if}
</li>
