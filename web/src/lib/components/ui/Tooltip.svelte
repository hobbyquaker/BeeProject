<script lang="ts" module>
	/** Once one tooltip was shown, the next ones open without delay for a moment. */
	let warmUntil = 0;
	/**
	 * Focus opens a tooltip only when it came from the keyboard, not when a dialog moves the
	 * focus on opening or a click focuses a button.
	 */
	let keyboard = false;
	if (typeof window !== 'undefined') {
		window.addEventListener('keydown', (e) => (keyboard = e.key === 'Tab'), true);
		window.addEventListener('pointerdown', () => (keyboard = false), true);
	}
</script>

<script lang="ts">
	/**
	 * A tooltip for whatever it wraps: <Tooltip text="Close"><button>…</button></Tooltip>.
	 * Opens on hover (after a short delay) and on keyboard focus; never on touch.
	 * For rich content pass a `content` snippet instead of `text`.
	 */
	import { computePosition, flip, offset, shift } from '@floating-ui/dom';
	import type { Snippet } from 'svelte';
	import Kbd from './Kbd.svelte';

	interface Props {
		text?: string;
		/** Shown as keys next to the text, e.g. "Ctrl K". */
		shortcut?: string;
		content?: Snippet;
		side?: 'top' | 'bottom' | 'left' | 'right';
		/** Milliseconds before it opens on hover. */
		delay?: number;
		disabled?: boolean;
		children: Snippet;
	}
	let {
		text,
		shortcut,
		content,
		side = 'top',
		delay = 450,
		disabled = false,
		children
	}: Props = $props();

	const uid = $props.id();
	const id = `bee-tip-${uid}`;
	let wrapper = $state<HTMLSpanElement>();
	let tip = $state<HTMLDivElement>();
	let open = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;

	const has = $derived(!disabled && (!!text || !!content));

	function anchor(): Element | null {
		return wrapper?.firstElementChild ?? null;
	}

	function show(immediate = false) {
		if (!has || open) return;
		clearTimeout(timer);
		const wait = immediate || Date.now() < warmUntil ? 0 : delay;
		timer = setTimeout(() => (open = true), wait);
	}

	function hide() {
		clearTimeout(timer);
		if (open) warmUntil = Date.now() + 400;
		open = false;
	}

	function onpointerover(e: PointerEvent) {
		if (e.pointerType === 'touch') return;
		show();
	}
	function onpointerout(e: PointerEvent) {
		// Moving between children of the anchor is not leaving it.
		const to = e.relatedTarget as Node | null;
		if (to && wrapper?.contains(to)) return;
		hide();
	}
	function onfocusin(e: FocusEvent) {
		const target = e.target as Element | null;
		if (keyboard && target?.matches?.(':focus-visible')) show(true);
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && open) hide();
	}

	$effect(() => {
		if (!open || !tip) return;
		const a = anchor();
		if (!a) return;
		const el = tip;
		document.body.appendChild(el);
		a.setAttribute('aria-describedby', id);
		let alive = true;
		void computePosition(a, el, {
			placement: side,
			strategy: 'fixed',
			middleware: [offset(7), flip(), shift({ padding: 8 })]
		}).then(({ x, y }) => {
			if (!alive) return;
			el.style.left = `${x}px`;
			el.style.top = `${y}px`;
			el.style.visibility = 'visible';
		});
		const close = () => hide();
		window.addEventListener('scroll', close, { capture: true, passive: true });
		return () => {
			alive = false;
			a.removeAttribute('aria-describedby');
			window.removeEventListener('scroll', close, { capture: true });
			el.remove();
		};
	});

	$effect(() => () => clearTimeout(timer));
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span
	bind:this={wrapper}
	class="contents"
	{onpointerover}
	{onpointerout}
	onpointerdown={hide}
	{onfocusin}
	onfocusout={hide}
	{onkeydown}
>
	{@render children()}
</span>

{#if open && has}
	<div
		bind:this={tip}
		{id}
		role="tooltip"
		class="pointer-events-none fixed top-0 left-0 z-[100] flex max-w-xs animate-fade-in items-center gap-2 rounded-md bg-[oklch(0.25_0.02_60)] px-2 py-1 text-xs leading-snug font-medium text-[oklch(0.97_0.01_85)] shadow-md dark:bg-[oklch(0.32_0.012_70)]"
		style="visibility: hidden"
	>
		{#if content}
			{@render content()}
		{:else}
			<span>{text}</span>
			{#if shortcut}<Kbd keys={shortcut} inverted />{/if}
		{/if}
	</div>
{/if}
