/** Reordering a list by its handles, with the pointer or the arrow keys. */
import type { Id } from '$lib/api';

export function moveTo<T>(list: readonly T[], from: number, to: number): T[] {
	const out = [...list];
	out.splice(to, 0, ...out.splice(from, 1));
	return out;
}

/** Between which positions an item at `index` of the new order belongs. */
export function positionAt(order: readonly { position: number }[], index: number): number {
	const prev = order[index - 1]?.position;
	const next = order[index + 1]?.position;
	if (prev === undefined && next === undefined) return order[index]?.position ?? 0;
	if (prev === undefined) return next! - 1;
	if (next === undefined) return prev + 1;
	return (prev + next) / 2;
}

/** `commit(order, id)` is called once, when the item lies somewhere else than before. */
export class Sortable {
	list = $state<HTMLElement | null>(null);
	dragging = $state<Id | null>(null);
	#order = $state.raw<Id[]>([]);

	constructor(
		readonly ids: () => Id[],
		readonly commit: (order: Id[], id: Id) => void
	) {}

	/** The order to show: under the pointer while dragging. */
	sort<T extends { id: Id }>(items: readonly T[]): T[] {
		if (this.dragging === null) return [...items];
		const place = (id: Id) => {
			const i = this.#order.indexOf(id);
			return i < 0 ? Infinity : i;
		};
		return [...items].sort((a, b) => place(a.id) - place(b.id));
	}

	start = (e: PointerEvent, id: Id) => {
		if (e.button !== 0) return;
		e.preventDefault();
		(e.currentTarget as HTMLElement).focus();
		const initial = this.ids();
		this.#order = initial;
		this.dragging = id;
		const move = (ev: PointerEvent) => {
			if (!this.list) return;
			// offsetTop ignores the running animation, so rows do not jump back and forth.
			const y = ev.clientY - this.list.getBoundingClientRect().top;
			const to = [...this.list.children].filter(
				(el) =>
					el instanceof HTMLElement &&
					el.dataset.id !== undefined &&
					el.dataset.id !== String(id) &&
					el.offsetTop + el.offsetHeight / 2 < y
			).length;
			const from = this.#order.indexOf(id);
			if (from >= 0 && to !== from) this.#order = moveTo(this.#order, from, to);
		};
		const stop = (keep: boolean) => {
			window.removeEventListener('pointermove', move);
			window.removeEventListener('pointerup', drop);
			window.removeEventListener('pointercancel', cancel);
			window.removeEventListener('keydown', key, true);
			const order = this.#order;
			if (keep && order.indexOf(id) !== initial.indexOf(id)) this.commit(order, id);
			this.dragging = null;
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

	/** Arrow keys on a handle. Returns the new index, or `null` if nothing moved. */
	key(e: KeyboardEvent, id: Id): number | null {
		const step = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0;
		if (!step) return null;
		e.preventDefault();
		const ids = this.ids();
		const from = ids.indexOf(id);
		const to = from + step;
		if (from < 0 || to < 0 || to >= ids.length) return null;
		this.commit(moveTo(ids, from, to), id);
		return to;
	}
}
