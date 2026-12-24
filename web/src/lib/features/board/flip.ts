/**
 * Glide instead of jump: remember where the cards are, let the DOM change, then animate each
 * card from its old place to the new one (FLIP). Used for everything that rearranges the
 * board: the slot following a drag, a drop, a rollback, a live update, a filter.
 */
export type Rects = Map<string, { x: number; y: number }>;

const SELECTOR = '[data-flip]';
/** Above this many moving cards an animation is noise (and work); they just move. */
const MAX_MOVING = 60;

export function reducedMotion(): boolean {
	return (
		typeof window !== 'undefined' &&
		typeof window.matchMedia === 'function' &&
		window.matchMedia('(prefers-reduced-motion: reduce)').matches
	);
}

export function measure(root: HTMLElement): Rects {
	const rects: Rects = new Map();
	for (const el of root.querySelectorAll<HTMLElement>(SELECTOR)) {
		const r = el.getBoundingClientRect();
		// Collapsed elements (the source of a drag) have no place worth remembering.
		if (r.height > 0) rects.set(el.dataset.flip!, { x: r.left, y: r.top });
	}
	return rects;
}

export function play(root: HTMLElement, before: Rects, skip?: ReadonlySet<string>): void {
	if (before.size === 0 || reducedMotion()) return;
	const viewH = window.innerHeight;
	const viewW = window.innerWidth;
	const moves: { el: HTMLElement; dx: number; dy: number }[] = [];
	for (const el of root.querySelectorAll<HTMLElement>(SELECTOR)) {
		const key = el.dataset.flip!;
		if (skip?.has(key)) continue;
		const old = before.get(key);
		if (!old) continue;
		// Layout position without a running animation's transform.
		for (const a of el.getAnimations()) if (a.id === 'bee-flip') a.cancel();
		const r = el.getBoundingClientRect();
		if (r.height === 0) continue;
		const dx = old.x - r.left;
		const dy = old.y - r.top;
		if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5) continue;
		// Neither the old nor the new place is on screen: nothing to see.
		const visibleNow = r.bottom > 0 && r.top < viewH && r.right > 0 && r.left < viewW;
		const visibleBefore =
			old.y + r.height > 0 && old.y < viewH && old.x + r.width > 0 && old.x < viewW;
		if (!visibleNow && !visibleBefore) continue;
		moves.push({ el, dx, dy });
		if (moves.length > MAX_MOVING) return;
	}
	for (const { el, dx, dy } of moves) {
		if (typeof el.animate !== 'function') return;
		const a = el.animate(
			[{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'translate(0, 0)' }],
			{ duration: 220, easing: 'cubic-bezier(0.16, 1, 0.3, 1)' }
		);
		a.id = 'bee-flip';
	}
}
