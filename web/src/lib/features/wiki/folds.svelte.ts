/**
 * What is folded away in the page tree. Everything is open unless somebody folded it, so new pages
 * are in sight. Kept per user in this browser.
 */
import { SvelteSet } from 'svelte/reactivity';
import { ancestors, followMove, type TreeIndex } from './tree';

const PREFIX = 'bee.wiki.folded.';
/**
 * Until 2026-12 the tree was folded by default and this held what was open. What is missing there was
 * folded by hand or never looked at, nobody can tell which, so it is dropped: the tree starts open.
 */
const OLD_KEY = 'bee.wiki.open';

function read(key: string): string[] {
	try {
		localStorage.removeItem(OLD_KEY);
		const saved: unknown = JSON.parse(localStorage.getItem(key) ?? '[]');
		return Array.isArray(saved) ? saved.filter((x) => typeof x === 'string') : [];
	} catch {
		return [];
	}
}

export class Folds {
	readonly #folded = new SvelteSet<string>();
	/**
	 * Folded by the user, but open because the page being read is in there. Not kept: next time the
	 * branch is folded again.
	 */
	readonly #revealed = new SvelteSet<string>();
	#key: string | null = null;

	/** Whose tree it is; reads what this user has folded. */
	use(user: number) {
		const key = PREFIX + user;
		if (key === this.#key) return;
		this.#key = key;
		this.#revealed.clear();
		this.#replace(this.#folded, read(key));
	}

	isOpen(path: string): boolean {
		return !this.#folded.has(path) || this.#revealed.has(path);
	}
	setOpen(path: string, open: boolean) {
		this.#revealed.delete(path);
		if (open) this.#folded.delete(path);
		else this.#folded.add(path);
		this.#keep();
	}
	/** Open everything above a page. */
	reveal(path: string) {
		for (const p of ancestors(path)) if (this.#folded.has(p)) this.#revealed.add(p);
	}

	openAll() {
		this.#folded.clear();
		this.#revealed.clear();
		this.#keep();
	}
	/** Fold everything, except for the way to the page being read. */
	foldAll(index: TreeIndex, current: string) {
		const branches = [...index.values()].filter((e) => e.node.children.length);
		this.#revealed.clear();
		this.#replace(
			this.#folded,
			branches.map((e) => e.node.path)
		);
		this.reveal(current);
		this.#keep();
	}

	/** A page got another path: what was folded stays folded. */
	followed(from: string, to: string) {
		if (from === to) return;
		for (const set of [this.#folded, this.#revealed])
			this.#replace(
				set,
				[...set].map((p) => followMove(p, from, to))
			);
		this.#keep();
	}
	/** A page that has lost its last subpage is not folded any more: the next one is in sight. */
	tidy(index: TreeIndex) {
		const leaves = [...this.#folded].filter((p) => index.get(p)?.node.children.length === 0);
		if (!leaves.length) return;
		for (const p of leaves) {
			this.#folded.delete(p);
			this.#revealed.delete(p);
		}
		this.#keep();
	}

	#replace(set: Set<string>, paths: string[]) {
		set.clear();
		for (const p of paths) set.add(p);
	}
	#keep() {
		if (this.#key === null) return;
		try {
			if (this.#folded.size) localStorage.setItem(this.#key, JSON.stringify([...this.#folded]));
			else localStorage.removeItem(this.#key);
		} catch {
			// not persisted
		}
	}
}
