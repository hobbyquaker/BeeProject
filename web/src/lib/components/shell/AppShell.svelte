<script lang="ts">
	/**
	 * The frame around every signed-in page: sidebar, top bar and the scrolling main area.
	 * Below `lg` the sidebar becomes an off-canvas drawer.
	 * The phone layout has a frame of its own (features/mobile/PhoneFrame).
	 */
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { Drawer } from '$lib/components/ui';
	import { AssistantHost } from '$lib/features/assistant';
	import OfflineLine from '$lib/features/shopping/OfflineLine.svelte';
	import { ticks, worksOffline } from '$lib/features/shopping/ticks.svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { connection } from '$lib/stores/connection.svelte';
	import { live } from '$lib/stores/live.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import Sidebar from './Sidebar.svelte';
	import Topbar from './Topbar.svelte';

	let { children }: { children: Snippet } = $props();

	/** With the assistant beside it the page can get narrow: then the sidebar gives way first. */
	let windowWidth = $state(1280);
	const tight = $derived((ui.sidePanel ?? 0) > 0 && windowWidth - 256 - ui.sidePanel! < 640);
	const collapsed = $derived(ui.sidebarCollapsed || tight);
</script>

<svelte:window bind:innerWidth={windowWidth} />

<a
	href="#main"
	class="sr-only z-[200] rounded-md bg-accent px-3 py-2 text-sm font-semibold text-on-accent focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
>
	{t('nav.skip')}
</a>
<div class="flex h-dvh overflow-hidden">
	<aside
		class="hidden shrink-0 border-r border-line bg-sunken/60 pl-[var(--safe-left)] transition-[width] duration-200 ease-out lg:block {collapsed
			? 'w-14'
			: 'w-64'}"
	>
		<Sidebar {collapsed} fixed={tight} />
	</aside>

	<div class="flex min-w-0 flex-1 flex-col">
		<Topbar />
		{#if worksOffline(page.url.pathname)}
			{#if connection.down || ticks.waiting}<OfflineLine />{/if}
		{:else if live.status === 'reconnecting' && !session.restored}
			<div
				class="shrink-0 bg-warning-soft px-4 py-1.5 text-center text-xs font-medium text-warning-text"
				role="status"
			>
				{t('live.reconnecting')}
			</div>
		{/if}
		<main id="main" tabindex="-1" class="min-h-0 flex-1 overflow-auto pb-safe outline-none">
			{@render children()}
		</main>
	</div>
	<!-- Beside the page, which gives way; on a narrow window over it. -->
	<AssistantHost full={viewport.isMobile} />
</div>

<Drawer
	bind:open={ui.mobileNavOpen}
	side="left"
	label={t('nav.main')}
	dim
	class="!w-72 max-w-[85vw] !bg-canvas pt-safe pb-safe"
>
	<Sidebar mobile onnavigate={() => (ui.mobileNavOpen = false)} />
</Drawer>
