/**
 * Dragging a page in the tree with the mouse. Rows carry `data-page`; the pointer's height in a
 * row says whether the page goes above, into or below it. Fingers scroll the tree and use the
 * "Move…" dialog, as the keyboard does.
 */
import { placeFor, type Place, type TreeIndex, type Zone } from './tree';

interface Options {
	index: () => TreeIndex;
	isOpen: (path: string) => boolean;
	open: (path: string) => void;
	drop: (path: string, place: Place) => void;
}

export class TreeDrag {
	list = $state<HTMLElement | null>(null);
	path = $state<string | null>(null);
	title = $state('');
	/** The row under the pointer and where the line is drawn; null when dropping does nothing. */
	over = $state.raw<{ path: string; zone: Zone } | null>(null);
	x = $state(0);
	y = $state(0);
	#place: Place | null = null;
	#justDragged = false;

	constructor(readonly o: Options) {}

	/** The click that ends a drag must not follow the link. */
	click = (e: MouseEvent) => {
		if (!this.#justDragged) return;
		e.preventDefault();
		e.stopPropagation();
		this.#justDragged = false;
	};

	down = (e: PointerEvent, path: string, title: string) => {
		if (e.button !== 0 || e.pointerType === 'touch') return;
		this.#justDragged = false;
		const start = { x: e.clientX, y: e.clientY };
		let unfold: ReturnType<typeof setTimeout> | undefined;
		let waitingFor: string | null = null;

		const aim = (ev: PointerEvent) => {
			const row = document
				.elementFromPoint(ev.clientX, ev.clientY)
				?.closest<HTMLElement>('[data-page]');
			const over = row && this.list?.contains(row) ? row.dataset.page! : null;
			let next: typeof this.over = null;
			this.#place = null;
			if (over && row) {
				const box = row.getBoundingClientRect();
				const at = (ev.clientY - box.top) / box.height;
				const zone: Zone = at < 0.28 ? 'before' : at > 0.72 ? 'after' : 'inside';
				this.#place = placeFor(this.o.index(), path, over, zone, this.o.isOpen(over));
				if (this.#place) next = { path: over, zone };
			}
			this.over = next;
			// Staying on a folded page unfolds it.
			const wait = next?.zone === 'inside' && !this.o.isOpen(next.path) ? next.path : null;
			if (wait !== waitingFor) {
				clearTimeout(unfold);
				waitingFor = wait;
				if (wait) unfold = setTimeout(() => this.o.open(wait), 650);
			}
			// Near the edge the tree scrolls along.
			const view = this.list?.getBoundingClientRect();
			if (view && this.list) {
				if (ev.clientY < view.top + 28) this.list.scrollTop -= 12;
				else if (ev.clientY > view.bottom - 28) this.list.scrollTop += 12;
			}
		};
		const move = (ev: PointerEvent) => {
			if (this.path === null) {
				if (Math.hypot(ev.clientX - start.x, ev.clientY - start.y) < 5) return;
				this.path = path;
				this.title = title;
				document.body.style.cursor = 'grabbing';
			}
			this.x = ev.clientX;
			this.y = ev.clientY;
			aim(ev);
		};
		const stop = (keep: boolean) => {
			clearTimeout(unfold);
			window.removeEventListener('pointermove', move);
			window.removeEventListener('pointerup', drop);
			window.removeEventListener('pointercancel', cancel);
			window.removeEventListener('keydown', key, true);
			document.body.style.cursor = '';
			this.#justDragged = this.path !== null;
			const place = this.#place;
			this.path = null;
			this.over = null;
			this.#place = null;
			if (keep && place) this.o.drop(path, place);
			setTimeout(() => (this.#justDragged = false), 0);
		};
		const drop = () => stop(true);
		const cancel = () => stop(false);
		const key = (ev: KeyboardEvent) => {
			if (ev.key !== 'Escape') return;
			ev.preventDefault();
			ev.stopPropagation();
			cancel();
		};
		window.addEventListener('pointermove', move);
		window.addEventListener('pointerup', drop);
		window.addEventListener('pointercancel', cancel);
		window.addEventListener('keydown', key, true);
	};
}
