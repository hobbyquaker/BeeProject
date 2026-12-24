<script lang="ts">
	/**
	 * The frame of the phone layout (D-17, task 23): an optional header, the scrolling content
	 * and a slot for the bottom tab bar, with the safe areas of the device respected.
	 *
	 *   <MobileShell>
	 *     {#snippet header()}…project switcher…{/snippet}
	 *     …page…
	 *     {#snippet tabbar()}…tabs…{/snippet}
	 *     {#snippet over()}…something in the place of header and page, which stay as they are…{/snippet}
	 *   </MobileShell>
	 */
	import type { Snippet } from 'svelte';

	interface Props {
		header?: Snippet;
		/** The page draws the line below its own bar. */
		flat?: boolean;
		tabbar?: Snippet;
		over?: Snippet;
		children: Snippet;
	}
	let { header, flat = false, tabbar, over, children }: Props = $props();
</script>

<!-- Ends above the on-screen keyboard where that covers the page (iOS, see features/mobile/device). -->
<div class="flex h-[calc(100dvh-var(--keyboard,0px))] flex-col overflow-hidden bg-canvas">
	<div class="relative flex min-h-0 flex-1 flex-col">
		<div class="contents" inert={over !== undefined}>
			{#if header}
				<header
					class="z-30 shrink-0 border-line bg-canvas/85 pt-safe px-safe backdrop-blur-md {flat
						? ''
						: 'border-b'}"
				>
					{@render header()}
				</header>
			{:else}
				<div class="shrink-0 pt-safe"></div>
			{/if}
			<main
				id="main"
				tabindex="-1"
				class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-safe outline-none"
			>
				{@render children()}
			</main>
		</div>
		{#if over}
			<!-- Above a task that is open (Drawer), too: one may ask about it. -->
			<div class="absolute inset-0 z-[45] flex flex-col bg-surface">{@render over()}</div>
		{/if}
	</div>
	{#if tabbar}
		<nav
			data-side-panel={over ? '' : undefined}
			class="shrink-0 border-t border-line bg-surface px-safe pb-safe {over
				? 'pointer-events-auto z-[46]'
				: 'z-30'}"
		>
			{@render tabbar()}
		</nav>
	{:else}
		<div class="shrink-0 pb-safe"></div>
	{/if}
</div>
