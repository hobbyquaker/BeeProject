/**
 * Tells rows of a scrolling list when they come near its visible part. The tree has every page open,
 * and the buttons of a row are most of its weight: they are made when one can get at them.
 */
export class Near {
	readonly #waiting = new Map<Element, () => void>();
	readonly #observer: IntersectionObserver;

	constructor(root: HTMLElement) {
		this.#observer = new IntersectionObserver(
			(entries) => {
				for (const { target, isIntersecting } of entries) {
					if (!isIntersecting) continue;
					this.#waiting.get(target)?.();
					this.#forget(target);
				}
			},
			// Far enough for the Tab key, which goes from row to row.
			{ root, rootMargin: '300px 0px' }
		);
	}

	/** Calls `then` once. Returns how to stop waiting. */
	watch(el: Element, then: () => void): () => void {
		this.#waiting.set(el, then);
		this.#observer.observe(el);
		return () => this.#forget(el);
	}
	#forget(el: Element) {
		this.#waiting.delete(el);
		this.#observer.unobserve(el);
	}
}
