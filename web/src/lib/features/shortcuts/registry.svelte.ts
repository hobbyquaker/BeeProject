/**
 * The keyboard shortcuts of the whole app, for the key handler and the cheat sheet (`?`).
 *
 * A view adds its own, for as long as it is mounted:
 *
 *   useShortcuts(() => ({
 *     id: 'view:wiki',                     // "view:<name>": listed first in the cheat sheet
 *     title: () => t('nav.wiki'),
 *     items: [
 *       { keys: 'E', label: () => t('edit'), run: edit, enabled: () => canEdit },
 *       { keys: '↑ ↓', label: () => t('walk') }      // no `run`: handled by the view, only listed
 *     ]
 *   }));
 *
 * With `run` it fires app-wide while mounted, but never while someone types, while a dialog, menu
 * or popover is open, or while a pointer is down. The same keys in a view win over the global ones.
 * An own key handler of a view keeps its keys by calling `preventDefault()`; for a longer
 * interaction that needs every key, hold the shortcuts: `const release = shortcuts.hold()`.
 * A subtree with `data-shortcuts="off"` keeps all keys to itself.
 */
import { SvelteMap } from 'svelte/reactivity';
import { untrack } from 'svelte';

export interface Shortcut {
	/** As in `<Kbd>`: "C", "G B" (one after the other), "Mod K". For a mere listing anything goes. */
	keys: string;
	/** Other keys for the same, listed next to `keys`. */
	or?: string[];
	label: () => string;
	/** Left out: the shortcut is only listed, the view handles it. */
	run?: () => void;
	enabled?: () => boolean;
	/** Also while typing in a field; only sensible with "Mod". */
	inFields?: boolean;
	/** Works, but is not worth a line in the cheat sheet. */
	hidden?: boolean;
}

export interface ShortcutGroup {
	id: string;
	title: () => string;
	/** A sentence on when they work ("while a card has the focus"). */
	hint?: () => string;
	items: Shortcut[];
}

const groups = new SvelteMap<string, ShortcutGroup>();
let held = 0;
let helpOpen = $state(false);

export const shortcuts = {
	/** Outside a component; returns the function that removes the group again. */
	register(group: ShortcutGroup): () => void {
		groups.set(group.id, group);
		return () => {
			if (groups.get(group.id) === group) groups.delete(group.id);
		};
	},
	get groups(): ShortcutGroup[] {
		return [...groups.values()];
	},
	/** Everything that can fire now, in the order of registration. */
	get active(): (Shortcut & { run: () => void })[] {
		return [...groups.values()]
			.flatMap((g) => g.items)
			.filter((s): s is Shortcut & { run: () => void } => !!s.run && s.enabled?.() !== false);
	},
	/** Keep all shortcuts quiet until the returned function is called. */
	hold(): () => void {
		held++;
		let done = false;
		return () => {
			if (!done) held--;
			done = true;
		};
	},
	get held(): boolean {
		return held > 0;
	},
	/** The cheat sheet. */
	get helpOpen(): boolean {
		return helpOpen;
	},
	set helpOpen(v: boolean) {
		helpOpen = v;
	}
};

/** Register a group for the lifetime of the calling component. */
export function useShortcuts(group: () => ShortcutGroup): void {
	$effect(() => {
		const g = group();
		return untrack(() => shortcuts.register(g));
	});
}
