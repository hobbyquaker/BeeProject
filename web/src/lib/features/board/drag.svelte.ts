/**
 * Moving a card by hand: with the mouse (drag after a few pixels), with a finger (press and
 * hold, then drag) and with the keyboard (Space picks up, arrows move, Space drops, Escape
 * puts it back).
 *
 * The controller owns the gesture and a floating copy of the card that follows the pointer.
 * The board renders from `drag.moving`: a slot where the card would land. Nothing is sent to
 * the server before the drop; `commit` does that.
 *
 * What it expects in the DOM below `root()`:
 *   [data-column-id="<status id>"]   a column, containing
 *   [data-column-body]               its scrolling list (position: relative), containing
 *   [data-card-id="<task id>"]       a card's wrapper with the card itself as [data-card] inside
 *                                    ([data-drag-source] on the collapsed one being moved)
 *   [data-parent-id="<task id>"]     on the wrapper of a subtask's card
 *   [data-slot]                      the slot
 *
 * A task's card lands at a place in a column. A subtask's card (`snaps`) only changes its column:
 * its place there is given, so no place is looked for, and the slot shows up when it is dropped.
 */
import { tick } from 'svelte';
import type { Id } from '$lib/api';
import { reducedMotion } from './flip';

export interface Place {
	statusId: Id;
	/** Among the visible tasks of that column, not counting the moved one (0 for a card that snaps). */
	index: number;
}

export interface Moving extends Place {
	id: Id;
	/** Height of the card's wrapper, for the slot. */
	height: number;
	mode: 'pointer' | 'keyboard';
	/** Only the column can be chosen. */
	snap: boolean;
	/** The column cannot be chosen: the status follows from the subtasks. */
	fixed: boolean;
	/** Somebody tried another column all the same. */
	refused: boolean;
	/** The pointer let go; the copy flies to the slot. */
	landing: boolean;
	origin: Place;
}

export interface DragOptions {
	root: () => HTMLElement | null | undefined;
	/** May this card be moved? */
	enabled: (id: Id) => boolean;
	/** Where a card stands now, or `null` if it is not on the board. */
	locate: (id: Id) => Place | null;
	/** Does this card only change its column? */
	snaps?: (id: Id) => boolean;
	/** Does this card stay in its column? */
	fixed?: (id: Id) => boolean;
	/** The column ids from left to right. */
	columns: () => Id[];
	/** Visible tasks in a column, not counting the card `without`. */
	size: (statusId: Id, without: Id) => number;
	commit: (id: Id, to: Place, from: Place) => void;
	/** For screen readers and tests: what just happened. */
	onEvent?: (event: 'pickup' | 'move' | 'refused' | 'drop' | 'cancel', moving: Moving) => void;
}

const MOUSE_SLOP = 5;
const TOUCH_SLOP = 9;
const LONG_PRESS_MS = 240;
const STICK = 4;
const EASE = 'cubic-bezier(0.16, 1, 0.3, 1)';

interface Press {
	id: Id;
	el: HTMLElement;
	x: number;
	y: number;
	pointerId: number;
	touch: boolean;
	timer: ReturnType<typeof setTimeout> | undefined;
}

export function createDrag(o: DragOptions) {
	let moving = $state<Moving | null>(null);
	let press: Press | null = null;
	let ghost: HTMLElement | null = null;
	let grab = { x: 0, y: 0 };
	let point = { x: 0, y: 0 };
	let frame = 0;
	let settling = false;
	let lastTouch = 0;

	// ── the gesture ──────────────────────────────────────────────────────────
	function onpointerdown(e: PointerEvent, id: Id) {
		if (e.pointerType === 'touch') lastTouch = Date.now();
		if (!o.enabled(id) || settling || moving || press) return;
		if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
		if ((e.target as Element).closest?.('[data-no-drag]')) return;
		const touch = e.pointerType === 'touch';
		press = {
			id,
			el: e.currentTarget as HTMLElement,
			x: e.clientX,
			y: e.clientY,
			pointerId: e.pointerId,
			touch,
			timer: touch ? setTimeout(() => press && begin(), LONG_PRESS_MS) : undefined
		};
		point = { x: e.clientX, y: e.clientY };
		window.addEventListener('pointermove', onpointermove);
		window.addEventListener('pointerup', onpointerup);
		window.addEventListener('pointercancel', onpointercancel);
		window.addEventListener('blur', onpointercancel);
	}

	function release() {
		if (press) clearTimeout(press.timer);
		press = null;
		window.removeEventListener('pointermove', onpointermove);
		window.removeEventListener('pointerup', onpointerup);
		window.removeEventListener('pointercancel', onpointercancel);
		window.removeEventListener('blur', onpointercancel);
	}

	function onpointermove(e: PointerEvent) {
		if (!press || e.pointerId !== press.pointerId) return;
		point = { x: e.clientX, y: e.clientY };
		if (moving) {
			placeGhost();
			return;
		}
		const far = Math.hypot(e.clientX - press.x, e.clientY - press.y);
		if (press.touch) {
			// The finger moved before the hold was over: that is scrolling, not picking up.
			if (far > TOUCH_SLOP) release();
		} else if (far > MOUSE_SLOP) begin();
	}

	function onpointerup(e: PointerEvent) {
		if (press && e.pointerId !== press.pointerId) return;
		if (moving?.mode === 'pointer') {
			swallowClick();
			void drop();
		} else release();
	}

	function onpointercancel() {
		if (moving?.mode === 'pointer') void cancel();
		else release();
	}

	/** The click that ends a drag must not open the card. */
	function swallowClick() {
		const stop = (e: Event) => {
			e.preventDefault();
			e.stopPropagation();
		};
		window.addEventListener('click', stop, { capture: true, once: true });
		setTimeout(() => window.removeEventListener('click', stop, { capture: true }), 0);
	}

	function begin() {
		const p = press;
		if (!p) return;
		clearTimeout(p.timer);
		const at = o.locate(p.id);
		const card = p.el.querySelector<HTMLElement>('[data-card]');
		if (!at || !card || !p.el.isConnected) return release();

		const rect = card.getBoundingClientRect();
		grab = { x: p.x - rect.left, y: p.y - rect.top };
		const copy = card.cloneNode(true) as HTMLElement;
		copy.removeAttribute('id');
		for (const el of copy.querySelectorAll('[id]')) el.removeAttribute('id');
		copy.inert = true;
		ghost = document.createElement('div');
		ghost.className = 'bee-drag-ghost';
		ghost.setAttribute('aria-hidden', 'true');
		ghost.style.cssText = `position:fixed;left:0;top:0;z-index:70;pointer-events:none;will-change:transform;width:${rect.width}px;height:${rect.height}px`;
		ghost.appendChild(copy);
		document.body.appendChild(ghost);
		// Next frame, so the lift (tilt, shadow) animates from the card's resting look.
		requestAnimationFrame(() => copy.classList.add('bee-drag-lifted'));

		moving = {
			id: p.id,
			...at,
			height: p.el.offsetHeight,
			mode: 'pointer',
			snap: !!o.snaps?.(p.id),
			fixed: !!o.fixed?.(p.id),
			refused: false,
			landing: false,
			origin: at
		};
		placeGhost();
		document.documentElement.classList.add('bee-board-dragging');
		window.getSelection()?.removeAllRanges();
		if (p.touch) navigator.vibrate?.(8);
		window.addEventListener('keydown', onEscape, true);
		o.onEvent?.('pickup', moving);
		frame = requestAnimationFrame(loop);
	}

	function ghostPos() {
		return { x: point.x - grab.x, y: point.y - grab.y };
	}

	function placeGhost() {
		if (!ghost) return;
		const { x, y } = ghostPos();
		ghost.style.transform = `translate3d(${x}px, ${y}px, 0)`;
	}

	function loop() {
		if (!moving || moving.mode !== 'pointer' || settling) return;
		autoscroll();
		hitTest();
		frame = requestAnimationFrame(loop);
	}

	function columnEl(statusId: Id): HTMLElement | null {
		return o.root()?.querySelector<HTMLElement>(`[data-column-id="${statusId}"]`) ?? null;
	}

	/**
	 * Find the column under the pointer and the place in it: behind every task whose middle the
	 * upper edge of the carried card has passed. The places are those without the slot, so tall
	 * and short cards change places alike, after half of the other one.
	 */
	function hitTest() {
		const root = o.root();
		if (!root || !moving || !ghost) return;
		let best: HTMLElement | null = null;
		let bestDist = Infinity;
		for (const col of root.querySelectorAll<HTMLElement>('[data-column-id]')) {
			const r = col.getBoundingClientRect();
			const d = point.x < r.left ? r.left - point.x : point.x > r.right ? point.x - r.right : 0;
			if (d < bestDist) {
				bestDist = d;
				best = col;
			}
		}
		if (moving.fixed && best) {
			const home = columnEl(moving.origin.statusId);
			const refused = best !== home;
			if (refused !== moving.refused) moving.refused = refused;
			best = home;
		}
		const body = best?.querySelector<HTMLElement>('[data-column-body]');
		if (!best || !body) return;
		const statusId = Number(best.dataset.columnId);
		if (moving.snap) {
			if (statusId !== moving.statusId) moving.statusId = statusId;
			return;
		}
		const top = ghostPos().y - body.getBoundingClientRect().top + body.scrollTop;
		// Layout positions (offsetTop), so cards that are still gliding do not confuse the count.
		const slot = body.querySelector<HTMLElement>('[data-slot]')?.parentElement;
		const slotTop = slot ? slot.offsetTop : Infinity;
		const room = slot ? slot.offsetHeight : 0;
		let index = 0;
		// Among the tasks; the subtasks stand below them.
		for (const el of body.querySelectorAll<HTMLElement>(
			'[data-card-id]:not([data-drag-source]):not([data-parent-id])'
		)) {
			const below = el.offsetTop > slotTop;
			const middle = el.offsetTop + el.offsetHeight / 2 - (below ? room : 0);
			// A little resistance, so a trembling hand does not make them flutter.
			if (middle < top + (slot ? (below ? -STICK : STICK) : 0)) index++;
			else break;
		}
		if (statusId !== moving.statusId || index !== moving.index) {
			moving.statusId = statusId;
			moving.index = index;
		}
	}

	function autoscroll() {
		const root = o.root();
		if (!root || !moving) return;
		const pull = (near: number, far: number, edge: number, max: number) =>
			near < edge
				? -max * (1 - Math.max(0, near) / edge)
				: far < edge
					? max * (1 - Math.max(0, far) / edge)
					: 0;
		const r = root.getBoundingClientRect();
		// Narrow boards (a phone shows one column) scroll slower, or a column flies past.
		const vx = pull(
			point.x - r.left,
			r.right - point.x,
			Math.min(72, r.width / 6),
			r.width < 700 ? 9 : 18
		);
		if (vx) root.scrollLeft += vx;
		const body = columnEl(moving.statusId)?.querySelector<HTMLElement>('[data-column-body]');
		if (body && !moving.snap) {
			const b = body.getBoundingClientRect();
			const vy = pull(point.y - b.top, b.bottom - point.y, 56, 16);
			if (vy) body.scrollTop += vy;
		}
	}

	function onEscape(e: KeyboardEvent) {
		if (e.key !== 'Escape' || moving?.mode !== 'pointer') return;
		e.preventDefault();
		e.stopPropagation();
		void cancel();
	}

	/** Let the copy fly to the slot, then hand over. */
	async function settle(commit: boolean) {
		if (!moving || settling) return;
		settling = true;
		cancelAnimationFrame(frame);
		window.removeEventListener('keydown', onEscape, true);
		release();
		const g = ghost;
		if (moving.snap) {
			// Now show where it goes, even if that is out of sight in a long column.
			moving.landing = true;
			await tick();
			o.root()
				?.querySelector('[data-slot]')
				?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
		}
		const slot = o.root()?.querySelector<HTMLElement>('[data-slot]');
		if (g && slot && !reducedMotion() && typeof g.animate === 'function') {
			const to = slot.getBoundingClientRect();
			g.firstElementChild?.classList.remove('bee-drag-lifted');
			const a = g.animate(
				[
					{ transform: g.style.transform },
					{ transform: `translate3d(${to.left}px, ${to.top}px, 0)` }
				],
				{ duration: commit ? 170 : 240, easing: EASE, fill: 'forwards' }
			);
			await Promise.race([a.finished.catch(() => {}), new Promise((r) => setTimeout(r, 400))]);
		}
		finish(commit);
	}

	function finish(commit: boolean) {
		const m = moving;
		ghost?.remove();
		ghost = null;
		cancelAnimationFrame(frame);
		window.removeEventListener('keydown', onEscape, true);
		release();
		document.documentElement.classList.remove('bee-board-dragging');
		settling = false;
		if (!m) return;
		// Same tick: the card takes the slot's place without a frame in between.
		moving = null;
		if (commit) {
			if (m.statusId !== m.origin.statusId || (!m.snap && m.index !== m.origin.index))
				o.commit(m.id, { statusId: m.statusId, index: m.index }, m.origin);
			o.onEvent?.('drop', m);
		} else o.onEvent?.('cancel', m);
	}

	function drop(): Promise<void> {
		if (moving?.mode === 'keyboard') {
			finish(true);
			return Promise.resolve();
		}
		return settle(true);
	}

	async function cancel(): Promise<void> {
		if (!moving || settling) return;
		if (moving.mode === 'keyboard') return finish(false);
		cancelAnimationFrame(frame);
		moving.statusId = moving.origin.statusId;
		moving.index = moving.origin.index;
		await tick();
		await settle(false);
	}

	// ── keyboard ─────────────────────────────────────────────────────────────
	function pickUp(id: Id, wrapper: HTMLElement | null): boolean {
		if (!o.enabled(id) || moving || settling) return false;
		const at = o.locate(id);
		if (!at || !wrapper) return false;
		moving = {
			id,
			...at,
			height: wrapper.offsetHeight,
			mode: 'keyboard',
			snap: !!o.snaps?.(id),
			fixed: !!o.fixed?.(id),
			refused: false,
			landing: false,
			origin: at
		};
		o.onEvent?.('pickup', moving);
		return true;
	}

	/** Keys while a card is picked up with the keyboard. Returns true if the key was used. */
	function onkeydown(e: KeyboardEvent): boolean {
		const m = moving;
		if (!m || m.mode !== 'keyboard') return false;
		const cols = o.columns();
		const col = cols.indexOf(m.statusId);
		const size = o.size(m.statusId, m.id);
		const go = (statusId: Id, index: number) => {
			if (m.snap && statusId === m.statusId) return;
			m.refused = m.fixed && statusId !== m.statusId;
			if (m.refused) return o.onEvent?.('refused', m);
			const max = o.size(statusId, m.id);
			m.statusId = statusId;
			m.index = Math.max(0, Math.min(index, max));
			o.onEvent?.('move', m);
		};
		switch (e.key) {
			case 'ArrowUp':
				go(m.statusId, Math.min(m.index, size) - 1);
				break;
			case 'ArrowDown':
				go(m.statusId, m.index + 1);
				break;
			case 'ArrowLeft':
				if (col > 0) go(cols[col - 1], m.index);
				break;
			case 'ArrowRight':
				if (col >= 0 && col < cols.length - 1) go(cols[col + 1], m.index);
				break;
			case 'Home':
				go(m.statusId, 0);
				break;
			case 'End':
				go(m.statusId, size);
				break;
			case ' ':
			case 'Enter':
				void drop();
				break;
			case 'Escape':
				e.stopPropagation();
				void cancel();
				break;
			case 'Tab':
				void cancel();
				return false;
			default:
				return false;
		}
		e.preventDefault();
		return true;
	}

	/** Once per board: touch scrolling has to be held back while a finger carries a card. */
	function mount(): () => void {
		const hold = (e: TouchEvent) => {
			if (moving?.mode === 'pointer' && e.cancelable) e.preventDefault();
		};
		const menu = (e: Event) => {
			// A long press must pick the card up, not open the browser's link menu.
			if (press?.touch || moving?.mode === 'pointer' || Date.now() - lastTouch < 1200)
				if ((e.target as Element).closest?.('[data-card-id]')) e.preventDefault();
		};
		document.addEventListener('touchmove', hold, { passive: false });
		document.addEventListener('contextmenu', menu);
		return () => {
			document.removeEventListener('touchmove', hold);
			document.removeEventListener('contextmenu', menu);
			abort();
		};
	}

	/** Stop at once, without animation or commit (the card is gone, the board unmounts). */
	function abort() {
		if (moving || press || ghost) {
			const had = moving;
			moving = null;
			finish(false);
			if (had) o.onEvent?.('cancel', had);
		}
	}

	return {
		get moving(): Moving | null {
			return moving;
		},
		onpointerdown,
		onkeydown,
		pickUp,
		drop,
		cancel,
		abort,
		mount
	};
}

export type Drag = ReturnType<typeof createDrag>;
