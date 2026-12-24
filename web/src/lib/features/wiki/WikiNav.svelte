<script lang="ts">
	/** The left side of the wiki: search, overview, recent changes and the page tree. */
	import { ChevronsDownUp, ChevronsUpDown, Clock, Ellipsis, House, Plus } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { IconButton, Menu, MenuItem, Skeleton } from '$lib/components/ui';
	import { movePage } from './actions';
	import { TreeDrag } from './drag.svelte';
	import { t } from './messages';
	import MirrorStatus from './MirrorStatus.svelte';
	import { Near } from './near';
	import SearchField from './SearchField.svelte';
	import { newPageHref } from './text';
	import TreeRow from './TreeRow.svelte';
	import { wiki } from './wiki.svelte';

	let { onsubmit }: { onsubmit?: () => void } = $props();

	const current = $derived(page.params.path ?? '');
	/** Zero while it is not on the screen: beside the page in a narrow window. */
	let height = $state(0);
	const shown = $derived(height > 0);
	/** A page just written is in the tree a moment later. */
	const known = $derived(wiki.index.has(current));

	// The page being read is in sight. Only when it changes: one may fold it away afterwards.
	$effect(() => {
		if (!known || !shown) return;
		const path = current;
		untrack(() => wiki.folds.reveal(path));
		void scrollTo(path);
	});
	async function scrollTo(path: string) {
		await tick();
		const until = performance.now() + 250;
		// Branches take a moment to slide open or shut, and the row moves with them.
		const attempt = () => {
			const list = drag.list;
			const row = list?.querySelector(`[data-page="${CSS.escape(path)}"]`);
			if (!list || !row || path !== current) return;
			const box = row.getBoundingClientRect();
			const view = list.getBoundingClientRect();
			if (box.top < view.top || box.bottom > view.bottom)
				list.scrollTop += box.top - view.top - (view.height - box.height) / 2;
			if (performance.now() < until) requestAnimationFrame(attempt);
		};
		attempt();
	}

	const branches = $derived(wiki.tree.some((n) => n.children.length > 0));
	function foldAll() {
		wiki.folds.foldAll(wiki.index, current);
		if (known) void scrollTo(current);
	}
	function openAll() {
		wiki.folds.openAll();
		if (known) void scrollTo(current);
	}

	const drag = new TreeDrag({
		index: () => wiki.index,
		isOpen: (path) => wiki.folds.isOpen(path),
		open: (path) => wiki.folds.setOpen(path, true),
		drop: (path, place) => void movePage(path, place)
	});

	const nearby = $derived(drag.list && new Near(drag.list));

	const atHome = $derived(page.url.pathname === '/wiki' && !page.url.searchParams.has('new'));

	const link = (active: boolean) =>
		`flex h-8 items-center gap-2 rounded-lg px-2 text-sm transition-colors duration-100 touch:h-11 ${
			active
				? 'bg-accent-soft font-semibold text-fg'
				: 'font-medium text-muted hover:bg-hover hover:text-fg'
		}`;
</script>

<div class="flex h-full min-h-0 flex-col">
	<div class="flex shrink-0 flex-col gap-2 px-3 pt-4 pb-2">
		<SearchField {onsubmit} />
		<nav aria-label={t('wiki.title')} class="flex flex-col gap-0.5">
			<a href="/wiki" class={link(atHome)} aria-current={atHome ? 'page' : undefined}>
				<House size={15} aria-hidden="true" />{t('nav.home')}
			</a>
			<a
				href="/wiki/_recent"
				class={link(page.url.pathname === '/wiki/_recent')}
				aria-current={page.url.pathname === '/wiki/_recent' ? 'page' : undefined}
			>
				<Clock size={15} aria-hidden="true" />{t('nav.recent')}
			</a>
		</nav>
	</div>
	<div class="flex shrink-0 items-center justify-between py-1 pr-3 pl-5">
		<h2 class="text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase">
			{t('nav.pages')}
		</h2>
		<div class="flex items-center">
			{#if branches}
				<Menu align="end">
					{#snippet trigger(props)}
						<IconButton {...props} icon={Ellipsis} size="sm" label={t('nav.view')} />
					{/snippet}
					<MenuItem icon={ChevronsUpDown} onselect={openAll}>{t('nav.expandAll')}</MenuItem>
					<MenuItem icon={ChevronsDownUp} onselect={foldAll}>{t('nav.collapseAll')}</MenuItem>
				</Menu>
			{/if}
			<IconButton
				icon={Plus}
				size="sm"
				label={t('action.new')}
				tooltipSide="right"
				href={newPageHref()}
			/>
		</div>
	</div>
	<nav
		bind:this={drag.list}
		bind:clientHeight={height}
		aria-label={t('nav.pages')}
		class="min-h-0 flex-1 overflow-y-auto px-3 pb-4 select-none"
	>
		{#if wiki.loaded && shown}
			<ul>
				{#each wiki.tree as node (node.path)}
					<TreeRow {node} {current} {drag} {nearby} />
				{:else}
					<li class="px-2 py-1.5 text-[0.8125rem] text-subtle">{t('nav.empty')}</li>
				{/each}
			</ul>
		{:else if !wiki.error}
			{#each ['w-24', 'w-36', 'w-28', 'w-20'] as width (width)}
				<div class="flex h-8 items-center px-2"><Skeleton class="h-3.5 {width}" /></div>
			{/each}
		{/if}
	</nav>
	<div class="shrink-0 px-3 pb-3 empty:hidden"><MirrorStatus /></div>
</div>

{#if drag.path}
	<div
		class="pointer-events-none fixed top-0 left-0 z-50 max-w-56 truncate rounded-lg border border-line bg-raised px-2.5 py-1.5 text-sm font-medium text-fg shadow-md"
		style="transform: translate({drag.x + 12}px, {drag.y + 8}px)"
	>
		{drag.title}
	</div>
{/if}
