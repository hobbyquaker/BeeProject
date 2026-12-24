<script lang="ts">
	/**
	 * Choose a square detail of a picture: drag to move (mouse or finger), pinch, the wheel or
	 * the slider to change the size, and the keyboard for both. The circle shows what an avatar
	 * shows; the square around it is what is saved.
	 */
	import { ZoomIn, ZoomOut } from '@lucide/svelte';
	import { IconButton, Slider } from '$lib/components/ui';
	import {
		initialCrop,
		maxZoom,
		panBy,
		placementStyle,
		zoomTo,
		type Crop,
		type PictureSize
	} from './crop';
	import { t } from './messages';

	interface Props {
		picture: PictureSize & { displayUrl: string };
		crop: Crop;
		disabled?: boolean;
		/** The stage, to give it the focus. */
		ref?: HTMLElement | null;
	}
	let { picture, crop = $bindable(), disabled = false, ref = $bindable(null) }: Props = $props();

	const uid = $props.id();
	let view = $state(0);
	let dragging = $state(false);
	const pointers = new Map<number, { x: number; y: number }>();
	const limit = $derived(maxZoom(picture));

	/** A position on the screen as a fraction of the stage. */
	function fraction(x: number, y: number): { x: number; y: number } {
		const r = ref?.getBoundingClientRect();
		if (!r || r.width === 0) return { x: 0.5, y: 0.5 };
		return { x: (x - r.left) / r.width, y: (y - r.top) / r.height };
	}

	function onpointerdown(e: PointerEvent) {
		if (disabled || (e.pointerType === 'mouse' && e.button !== 0)) return;
		ref?.setPointerCapture?.(e.pointerId);
		pointers.set(e.pointerId, { x: e.clientX, y: e.clientY });
		dragging = true;
	}

	function onpointermove(e: PointerEvent) {
		const before = pointers.get(e.pointerId);
		if (!before || view === 0) return;
		const now = { x: e.clientX, y: e.clientY };
		pointers.set(e.pointerId, now);
		if (pointers.size === 1) {
			crop = panBy(crop, picture, now.x - before.x, now.y - before.y, view);
			return;
		}
		// Two fingers: the distance between them is the size, their middle the position.
		const other = [...pointers.entries()].find(([id]) => id !== e.pointerId)?.[1];
		if (!other) return;
		const was = Math.hypot(before.x - other.x, before.y - other.y);
		const is = Math.hypot(now.x - other.x, now.y - other.y);
		let next = crop;
		if (was > 0 && is > 0)
			next = zoomTo(
				next,
				picture,
				next.zoom * (is / was),
				fraction((now.x + other.x) / 2, (now.y + other.y) / 2)
			);
		crop = panBy(next, picture, (now.x - before.x) / 2, (now.y - before.y) / 2, view);
	}

	function onpointerup(e: PointerEvent) {
		pointers.delete(e.pointerId);
		dragging = pointers.size > 0;
	}

	function onwheel(e: WheelEvent) {
		if (disabled) return;
		e.preventDefault();
		const delta = e.deltaMode === 1 ? e.deltaY * 16 : e.deltaY;
		crop = zoomTo(
			crop,
			picture,
			crop.zoom * Math.exp(-delta * 0.002),
			fraction(e.clientX, e.clientY)
		);
	}

	function onkeydown(e: KeyboardEvent) {
		if (disabled || e.ctrlKey || e.metaKey || e.altKey) return;
		const size = view || 256;
		const step = size * (e.shiftKey ? 0.25 : 0.05);
		let next: Crop | null = null;
		if (e.key === 'ArrowLeft') next = panBy(crop, picture, -step, 0, size);
		else if (e.key === 'ArrowRight') next = panBy(crop, picture, step, 0, size);
		else if (e.key === 'ArrowUp') next = panBy(crop, picture, 0, -step, size);
		else if (e.key === 'ArrowDown') next = panBy(crop, picture, 0, step, size);
		else if (e.key === '+' || e.key === '=') next = zoomTo(crop, picture, crop.zoom * 1.15);
		else if (e.key === '-' || e.key === '_') next = zoomTo(crop, picture, crop.zoom / 1.15);
		else if (e.key === '0' || e.key === 'Home') next = initialCrop(picture);
		if (!next) return;
		e.preventDefault();
		e.stopPropagation();
		crop = next;
	}
</script>

<div class="flex flex-col gap-3">
	<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
	<div
		bind:this={ref}
		bind:clientWidth={view}
		role="application"
		tabindex="0"
		aria-label={t('crop.label')}
		aria-describedby="{uid}-help"
		data-testid="crop-stage"
		class="relative aspect-square w-full touch-none overflow-hidden rounded-2xl bg-sunken select-none {dragging
			? 'cursor-grabbing'
			: 'cursor-grab'} {disabled ? 'opacity-70' : ''}"
		{onpointerdown}
		{onpointermove}
		{onpointerup}
		onpointercancel={onpointerup}
		{onwheel}
		{onkeydown}
	>
		{#if view > 0}
			<img
				src={picture.displayUrl}
				alt=""
				draggable="false"
				class="pointer-events-none absolute top-0 left-0 max-w-none will-change-transform"
				style={placementStyle(crop, picture, view)}
			/>
		{/if}
		<!-- What an avatar shows; the dimmed corners are saved too. -->
		<div
			class="pointer-events-none absolute inset-0 rounded-full shadow-[0_0_0_999px_rgb(0_0_0/0.45)] ring-2 ring-white/90 ring-inset"
		></div>
	</div>
	<p id="{uid}-help" class="sr-only">{t('crop.help')}</p>

	<div class="flex items-center gap-1">
		<IconButton
			icon={ZoomOut}
			label={t('zoomOut')}
			size="sm"
			disabled={disabled || crop.zoom <= 1}
			onclick={() => (crop = zoomTo(crop, picture, crop.zoom / 1.25))}
		/>
		<Slider
			label={t('zoom')}
			min={1}
			max={limit}
			step={0.01}
			value={Math.min(crop.zoom, limit)}
			disabled={disabled || limit <= 1}
			onchange={(v) => (crop = zoomTo(crop, picture, v))}
			class="mx-1"
		/>
		<IconButton
			icon={ZoomIn}
			label={t('zoomIn')}
			size="sm"
			disabled={disabled || crop.zoom >= limit}
			onclick={() => (crop = zoomTo(crop, picture, crop.zoom * 1.25))}
		/>
	</div>
</div>
