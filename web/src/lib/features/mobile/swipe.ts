/**
 * Swiping a thing sideways with a finger: the decision "is this a swipe or a scroll", how far it
 * follows, and whether letting go does something. `Swipe` is the arithmetic, `swipeable` puts it on
 * an element.
 */
import type { Attachment } from 'svelte/attachments';

export type Direction = 'left' | 'right';

/** Movement before a touch becomes a swipe or a scroll. */
const SLOP = 10;
/** The browser's own "back" gesture starts at the edge of the screen. */
const EDGE = 24;

export interface SwipeLimits {
	/** Width of the thing that is swiped. */
	width: number;
	/** Whether a swipe in this direction does anything. */
	can: (direction: Direction) => boolean;
}

export class Swipe {
	#limits: SwipeLimits;
	#axis: 'x' | 'y' | null = null;
	offset = 0;

	constructor(limits: SwipeLimits) {
		this.#limits = limits;
	}
	get axis(): 'x' | 'y' | null {
		return this.#axis;
	}
	/** How far it has to go: a third of the width, but never a stretch for the thumb. */
	get threshold(): number {
		return Math.min(112, this.#limits.width * 0.3);
	}
	/** What happens when the finger is lifted now. */
	get armed(): Direction | null {
		if (Math.abs(this.offset) < this.threshold) return null;
		const direction = this.offset > 0 ? 'right' : 'left';
		return this.#limits.can(direction) ? direction : null;
	}
	/** Take the finger's way since the start; `true` while the swipe owns the gesture. */
	move(dx: number, dy: number): boolean {
		if (this.#axis === null) {
			if (Math.hypot(dx, dy) < SLOP) return false;
			// Clearly sideways: a thumb scrolls in an arc, and that must not swipe.
			this.#axis = Math.abs(dx) > Math.abs(dy) * 1.4 ? 'x' : 'y';
		}
		if (this.#axis === 'y') return false;
		const direction = dx > 0 ? 'right' : 'left';
		// Nothing there: it gives a little, so one feels that.
		this.offset = this.#limits.can(direction) ? dx : dx * 0.12;
		return true;
	}
}

export interface SwipeOptions {
	can: (direction: Direction) => boolean;
	/** The finger moves: the offset in pixels and what letting go would do. */
	onmove: (offset: number, armed: Direction | null) => void;
	/** The finger is gone; `null`: put it back. */
	onend: (direction: Direction | null) => void;
}

/** Something under the finger scrolls sideways itself (a table, code), or must not be swiped. */
function keepsGesture(from: EventTarget | null, root: Element): boolean {
	for (let el = from as Element | null; el && el !== root; el = el.parentElement) {
		if (el.matches('input:not([type=radio]), textarea, [contenteditable], [data-no-swipe]'))
			return true;
		if (el.scrollWidth > el.clientWidth + 4 && /auto|scroll/.test(getComputedStyle(el).overflowX))
			return true;
	}
	return false;
}

export function swipeable(options: SwipeOptions): Attachment<HTMLElement> {
	return (node) => {
		let swipe: Swipe | null = null;
		let id = -1;
		let x = 0;
		let y = 0;
		let armed: Direction | null = null;
		let swallow = false;
		// Up and down stays with the browser, sideways comes to us.
		node.style.touchAction = 'pan-y pinch-zoom';

		function down(e: PointerEvent) {
			swallow = false;
			if (swipe) return end(null); // a second finger
			if (e.pointerType === 'mouse' || !e.isPrimary) return;
			if (e.clientX < EDGE || e.clientX > innerWidth - EDGE / 2) return;
			if (keepsGesture(e.target, node)) return;
			if (!options.can('left') && !options.can('right')) return;
			swipe = new Swipe({ width: node.clientWidth, can: options.can });
			({ pointerId: id, clientX: x, clientY: y } = e);
			armed = null;
		}
		function move(e: PointerEvent) {
			if (!swipe || e.pointerId !== id) return;
			const mine = swipe.move(e.clientX - x, e.clientY - y);
			if (swipe.axis === 'y') {
				swipe = null;
				return;
			}
			if (!mine) return;
			if (!node.hasPointerCapture(id)) node.setPointerCapture(id);
			if (swipe.armed !== armed) {
				armed = swipe.armed;
				if (armed) navigator.vibrate?.(10);
			}
			options.onmove(swipe.offset, armed);
		}
		function end(direction: Direction | null) {
			const swiped = swipe?.axis === 'x';
			swipe = null;
			if (!swiped) return;
			swallow = true;
			options.onend(direction);
		}
		const up = (e: PointerEvent) => {
			if (e.pointerId === id) end(swipe?.armed ?? null);
		};
		const cancel = (e: PointerEvent) => {
			if (e.pointerId === id) end(null);
		};
		/** The click that follows a swipe is not a tap. */
		function click(e: MouseEvent) {
			if (!swallow) return;
			swallow = false;
			e.preventDefault();
			e.stopPropagation();
		}
		node.addEventListener('pointerdown', down);
		node.addEventListener('pointermove', move);
		node.addEventListener('pointerup', up);
		node.addEventListener('pointercancel', cancel);
		node.addEventListener('click', click, true);
		return () => {
			node.removeEventListener('pointerdown', down);
			node.removeEventListener('pointermove', move);
			node.removeEventListener('pointerup', up);
			node.removeEventListener('pointercancel', cancel);
			node.removeEventListener('click', click, true);
			node.style.touchAction = '';
		};
	};
}

/** How far "pull to refresh" follows the finger: less and less. */
export function resist(distance: number, limit = 110): number {
	return distance <= 0 ? 0 : limit * (1 - Math.exp(-distance / (limit * 1.6)));
}
/** Pulled this far (after `resist`), letting go refreshes. */
export const PULL_ENOUGH = 56;
