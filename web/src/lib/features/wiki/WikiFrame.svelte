<script lang="ts">
	/** Around every view of the wiki: the navigation on the left, or in a drawer where it is narrow. */
	import { FilePlus2, ListTree } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { afterNavigate, beforeNavigate } from '$app/navigation';
	import { page } from '$app/state';
	import { Button, Drawer, ErrorState, IconButton } from '$lib/components/ui';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { onLive, onLiveReconnect } from '$lib/stores/live.svelte';
	import { t } from './messages';
	import MoveDialog from './MoveDialog.svelte';
	import { isWriting, newPageHref } from './text';
	import { wiki } from './wiki.svelte';
	import WikiNav from './WikiNav.svelte';

	let { children }: { children: Snippet } = $props();

	$effect(() => void wiki.load());
	let soon: ReturnType<typeof setTimeout> | undefined;
	$effect(() => () => clearTimeout(soon));
	onLive('wiki.tree_changed', () => {
		clearTimeout(soon);
		soon = setTimeout(() => void wiki.load(), 120);
	});
	onLiveReconnect(() => void wiki.load());

	/** There the bar with the tree is the header of the screen (PhoneBar). */
	const onPhone = inPhoneFrame();
	const writing = $derived(isWriting(page.url));

	/** Paper is white, also for those who like it dark on the screen. */
	let themeBefore: string | undefined;
	function light() {
		const root = document.documentElement;
		themeBefore ??= root.dataset.theme;
		root.dataset.theme = 'light';
	}
	function asBefore() {
		if (themeBefore) document.documentElement.dataset.theme = themeBefore;
		themeBefore = undefined;
	}

	// ---- Scrolling: a new page starts at the top, going back returns to where one was. ----------

	let view = $state<HTMLElement>();
	const places = new Map<string, number>();
	const placeOf = (url: URL) =>
		url.pathname +
		(url.searchParams.has('history') ? '?history' : url.searchParams.has('edit') ? '?edit' : '');

	beforeNavigate(({ from }) => {
		if (from?.url && view) places.set(placeOf(from.url), view.scrollTop);
	});
	afterNavigate(({ from, to, type }) => {
		wiki.navOpen = false;
		if (!to?.url || !view || (from?.url && placeOf(from.url) === placeOf(to.url))) return;
		// After writing, too: one is back at the place one has just corrected.
		const written = from?.url.searchParams.has('edit') && from.url.pathname === to.url.pathname;
		if (type !== 'popstate' && !written) {
			if (!to.url.hash) view.scrollTop = 0;
			return;
		}
		const goal = places.get(placeOf(to.url)) ?? 0;
		const until = Date.now() + 800;
		// The page is fetched first; stop as soon as there is enough of it.
		const attempt = () => {
			if (!view) return;
			view.scrollTop = goal;
			if (view.scrollTop < goal - 1 && Date.now() < until) requestAnimationFrame(attempt);
		};
		attempt();
	});
</script>

<svelte:window onbeforeprint={light} onafterprint={asBefore} />

<div class="wiki-frame @container h-full">
	<div class="flex h-full">
		<aside class="hidden w-72 shrink-0 border-r border-line @min-[56rem]:block">
			<WikiNav />
		</aside>
		<div
			bind:this={view}
			id="wiki-scroll"
			class="min-w-0 flex-1 overflow-y-auto {wiki.error && !wiki.loaded ? '' : 'pb-safe'}"
		>
			{#if !writing && !onPhone}
				<div
					class="wiki-chrome sticky top-0 z-10 flex h-12 items-center gap-1 border-b border-line bg-canvas/90 px-2 backdrop-blur-md sm:px-6 @min-[56rem]:hidden"
				>
					<Button variant="ghost" size="sm" icon={ListTree} onclick={() => (wiki.navOpen = true)}>
						{t('nav.all')}
					</Button>
					<span class="flex-1"></span>
					<IconButton icon={FilePlus2} label={t('action.new')} href={newPageHref()} />
				</div>
			{/if}
			{#if wiki.error && !wiki.loaded}
				<ErrorState error={wiki.error} onretry={() => wiki.load()} />
			{:else}
				{@render children()}
			{/if}
		</div>
	</div>
</div>

<Drawer
	bind:open={wiki.navOpen}
	side="left"
	label={t('nav.all')}
	dim
	class="!w-80 max-w-[88vw] !bg-canvas pt-safe pb-safe"
>
	<WikiNav onsubmit={() => (wiki.navOpen = false)} />
</Drawer>
<MoveDialog />
