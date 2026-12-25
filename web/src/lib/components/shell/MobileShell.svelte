<script lang="ts">
	/**
	 * The frame of the phone layout (D-17, task 23): an optional header, the scrolling content
	 * and a slot for the bottom tab bar, with the safe areas of the device respected. With `rail` the
	 * tabs stand at the left edge instead, from top to bottom: for a phone lying on its side. The page then
	 * reaches down to the edge of the screen, and what must stay clear of the home indicator
	 * (floating buttons, the end of a list) keeps `--safe-bottom` itself.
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
		rail?: boolean;
		over?: Snippet;
		children: Snippet;
	}
	let { header, flat = false, tabbar, rail = false, over, children }: Props = $props();
	const bar = $derived(over ? 'pointer-events-auto z-[46]' : 'z-30');
</script>

<!-- Ends above the on-screen keyboard where that covers the page (iOS, see features/mobile/device). -->
<div
	class="flex h-[calc(100dvh-var(--keyboard,0px))] overflow-hidden bg-canvas {rail
		? ''
		: 'flex-col'}"
>
	{#if tabbar && rail}
		<nav
			data-side-panel={over ? '' : undefined}
			class="shrink-0 [scrollbar-width:none] overflow-y-auto border-r border-line bg-surface pt-safe pb-safe pl-[var(--safe-left)] {bar}"
		>
			{@render tabbar()}
		</nav>
	{/if}
	<!-- The rail keeps the content clear of what the left edge has (a notch). -->
	<div
		class="relative flex min-h-0 min-w-0 flex-1 flex-col {tabbar && rail
			? '[--safe-left:0px]'
			: ''}"
	>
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
			<div class="absolute inset-0 z-[45] flex flex-col bg-surface {rail ? 'pb-safe' : ''}">
				{@render over()}
			</div>
		{/if}
	</div>
	{#if rail}
		<!-- The tabs are at the left. -->
	{:else if tabbar}
		<nav
			data-side-panel={over ? '' : undefined}
			class="shrink-0 border-t border-line bg-surface px-safe pb-safe {bar}"
		>
			{@render tabbar()}
		</nav>
	{:else}
		<div class="shrink-0 pb-safe"></div>
	{/if}
</div>
