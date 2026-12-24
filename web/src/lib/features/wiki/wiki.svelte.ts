/**
 * The page tree, shared by the navigation, the pickers and the pages, and what is folded in it.
 * `wiki.load()` once; the wiki's layout keeps it fresh.
 */
import { api, type WikiNode } from '$lib/api';
import { session } from '$lib/stores/session.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { Folds } from './folds.svelte';
import { indexTree, moveNode, type Place } from './tree';

class Wiki {
	tree = $state.raw<WikiNode[]>([]);
	loaded = $state(false);
	error = $state.raw<unknown>(null);
	readonly index = $derived(indexTree(this.tree));
	readonly folds = new Folds();
	/** The page the "move" dialog is about. */
	moving = $state<string | null>(null);
	/** The tree in its drawer, where there is no room for it beside the page. */
	navOpen = $state(false);
	/**
	 * Where one was reading when the pencil was pressed: the beginning of that paragraph. The editor
	 * opens there instead of at the top.
	 */
	readingAt: string | null = null;
	#ticket = 0;

	async load(): Promise<void> {
		const ticket = ++this.#ticket;
		try {
			const tree = await api.wiki.tree();
			if (ticket !== this.#ticket) return; // a newer answer is on its way
			this.folds.use(session.ownerId);
			this.tree = tree;
			this.folds.tidy(this.index);
			this.error = null;
			this.loaded = true;
		} catch (e) {
			if (ticket === this.#ticket) this.error = e;
		}
	}

	/** A page got another path. */
	followed(from: string, to: string) {
		this.folds.followed(from, to);
	}

	/** Move a page; the tree shows it at once. Returns the new path, or null if it failed. */
	async move(path: string, place: Place): Promise<string | null> {
		const before = this.tree;
		this.#ticket++;
		this.tree = moveNode(before, path, place);
		if (place.parent_path) this.folds.setOpen(place.parent_path, true);
		try {
			const page = await api.wiki.move(path, place.parent_path, place.before_path);
			this.followed(path, page.path);
			await this.load();
			return page.path;
		} catch (e) {
			this.tree = before;
			toast.error(e);
			void this.load();
			return null;
		}
	}
}

export const wiki = new Wiki();
