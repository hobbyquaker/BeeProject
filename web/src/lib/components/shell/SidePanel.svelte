<script lang="ts">
	/**
	 * A panel beside the page that stays open while one works in the page (the assistant). It is a
	 * column of the shell's row, so the page gives way instead of being covered; its edge is a handle
	 * (drag it, or the arrow keys). `full`: it covers the whole screen, as a dialog. `area`: it fills the
	 * room its parent gives it and is left by the tabs below it (the phone layout), so it has no close
	 * button; `onback` gives it an arrow.
	 *
	 * Head and footer keep their height whatever happens in them; the body scrolls. Escape closes it
	 * while the focus is inside. The task panel (Drawer) opens to the left of it (`ui.sidePanel`).
	 */
	import { ArrowLeft, X } from '@lucide/svelte';
	import { untrack, type Snippet } from 'svelte';
	import type { Attachment } from 'svelte/attachments';
	import { IconButton } from '$lib/components/ui';
	import { t } from '$lib/i18n/index.svelte';
	import { loopTab } from '$lib/utils/focus';
	import { ui } from '$lib/stores/ui.svelte';

	interface Props {
		label: string;
		/** The name of the handle for screen readers. */
		resizeLabel: string;
		full?: boolean;
		area?: boolean;
		onback?: () => void;
		/** The wanted width in pixels; what is shown leaves the page its room. */
		width?: number;
		min?: number;
		max?: number;
		onclose: () => void;
		/** After a drag or a key, once. */
		onresize?: (width: number) => void;
		/** Left of the close button. */
		head: Snippet;
		footer?: Snippet;
		children: Snippet;
		/** For the whole panel, head and footer included (files dropped on it). */
		attach?: Attachment<HTMLElement>;
	}
	let {
		label,
		resizeLabel,
		full: covers = false,
		area = false,
		onback,
		width = $bindable(400),
		min = 320,
		max = 900,
		onclose,
		onresize,
		head,
		footer,
		children,
		attach
	}: Props = $props();

	/** Nothing of the page is to be seen beside it. */
	const full = $derived(covers || area);
	/** What the page keeps at least, the sidebar not counted. */
	const PAGE = 380;
	const STEP = 16;

	let windowWidth = $state(1280);
	const sidebar = $derived(windowWidth < 1024 ? 0 : ui.sidebarCollapsed ? 56 : 256);
	const most = $derived(Math.max(min, Math.min(max, windowWidth - sidebar - PAGE)));
	const clamp = (v: number) => Math.round(Math.min(most, Math.max(min, v || min)));
	const shown = $derived(clamp(width));
	let dragging = $state(false);
	let panel = $state<HTMLElement>();

	$effect(() => {
		ui.sidePanel = full ? 0 : shown;
	});
	$effect(() => () => {
		ui.sidePanel = null;
	});

	// Covering the page: the focus goes in, and back to where it was. A tab that was tapped keeps it.
	$effect(() => {
		if (!full || !panel) return;
		const before = document.activeElement;
		if (area && before?.closest('nav')) return;
		if (!panel.contains(before)) untrack(() => panel)?.focus();
		return () => {
			if (before instanceof HTMLElement && before.isConnected) before.focus();
		};
	});

	function onkeydown(e: KeyboardEvent) {
		if (e.defaultPrevented) return;
		if (e.key === 'Escape') {
			// The task panel would close too: it listens on the document.
			e.stopPropagation();
			e.preventDefault();
			onclose();
		} else if (covers && panel) loopTab(e, panel);
	}
	/** A real listener: Svelte's own runs only after those on the document. */
	const keys: Attachment<HTMLElement> = (el) => {
		el.addEventListener('keydown', onkeydown);
		return () => el.removeEventListener('keydown', onkeydown);
	};

	function drag(e: PointerEvent) {
		if (e.button !== 0) return;
		e.preventDefault();
		const handle = e.currentTarget as HTMLElement;
		handle.setPointerCapture?.(e.pointerId);
		const from = e.clientX;
		const start = shown;
		const ctl = new AbortController();
		dragging = true;
		const move = (m: PointerEvent) => (width = clamp(start + from - m.clientX));
		const end = () => {
			dragging = false;
			ctl.abort();
			if (width !== start) onresize?.(width);
		};
		handle.addEventListener('pointermove', move, { signal: ctl.signal });
		handle.addEventListener('pointerup', end, { signal: ctl.signal });
		handle.addEventListener('pointercancel', end, { signal: ctl.signal });
	}
	function onhandlekey(e: KeyboardEvent) {
		const step = e.shiftKey ? STEP * 8 : STEP;
		const goal = { ArrowLeft: shown + step, ArrowRight: shown - step, Home: min, End: most }[e.key];
		if (goal === undefined) return;
		e.preventDefault();
		width = clamp(goal);
		onresize?.(width);
	}
</script>

<svelte:window bind:innerWidth={windowWidth} />

<div
	bind:this={panel}
	{@attach keys}
	{@attach attach}
	data-side-panel
	role={covers ? 'dialog' : area ? 'region' : 'complementary'}
	aria-modal={covers ? 'true' : undefined}
	aria-label={label}
	tabindex="-1"
	style:width={full ? undefined : `${shown}px`}
	class="pointer-events-auto flex min-h-0 flex-col bg-surface outline-none {area
		? 'flex-1 pt-safe px-safe'
		: covers
			? 'fixed inset-x-0 top-0 bottom-[var(--keyboard,0px)] z-[45] animate-fade-in pt-safe px-safe'
			: 'relative z-[41] h-full shrink-0 border-l border-line'} {dragging ? 'select-none' : ''}"
>
	{#if !full}
		<!-- A splitter that takes the focus is the ARIA pattern for this. -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
		<div
			role="separator"
			aria-orientation="vertical"
			aria-label={resizeLabel}
			aria-valuenow={shown}
			aria-valuemin={min}
			aria-valuemax={most}
			tabindex="0"
			class="absolute inset-y-0 -left-1.5 z-10 w-3 cursor-col-resize touch-none outline-none after:absolute after:inset-y-0 after:left-[5px] after:w-[3px] after:transition-colors hover:after:bg-accent focus-visible:after:bg-ring {dragging
				? 'after:bg-accent'
				: ''}"
			onpointerdown={drag}
			onkeydown={onhandlekey}
		></div>
	{/if}
	<div class="flex h-14 shrink-0 items-center gap-1 border-b border-line pr-2 pl-3 lying:h-11">
		{#if onback}
			<IconButton
				icon={ArrowLeft}
				label={t('common.back')}
				tooltip={false}
				class="-ml-2"
				onclick={onback}
			/>
		{/if}
		<div class="flex min-w-0 flex-1 items-center gap-1">{@render head()}</div>
		{#if !area}
			<IconButton icon={X} label={t('common.close')} tooltip={false} onclick={onclose} />
		{/if}
	</div>
	<div class="flex min-h-0 flex-1 flex-col">{@render children()}</div>
	{#if footer}
		<div class="shrink-0 border-t border-line {covers ? 'pb-safe' : ''}">{@render footer()}</div>
	{/if}
</div>
