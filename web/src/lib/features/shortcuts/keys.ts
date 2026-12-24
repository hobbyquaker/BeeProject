/** The logic behind the shortcuts, without any DOM state: notation, matching, and who has the keys. */

/**
 * A shortcut in the notation of `<Kbd>`: "C", "?", "Mod K" (Ctrl, or ⌘ on a Mac), or keys pressed
 * one after the other, "G B".
 */
export interface ParsedKeys {
	mod: boolean;
	/** Lower case for letters. */
	sequence: string[];
}

export function parseKeys(keys: string): ParsedKeys {
	const parts = keys.split(/\s+/).filter(Boolean);
	const mod = parts[0] === 'Mod';
	return { mod, sequence: (mod ? parts.slice(1) : parts).map(normalizeKey) };
}

function normalizeKey(key: string): string {
	return key.length === 1 ? key.toLowerCase() : key;
}

type KeyInput = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'altKey' | 'shiftKey'>;

/** The key of an event as shortcuts know it, or `null` when no shortcut can mean it. */
export function readKey(e: KeyInput): { mod: boolean; key: string } | null {
	if (e.altKey || ['Shift', 'Control', 'Meta', 'Alt', 'AltGraph', 'Dead'].includes(e.key))
		return null;
	// Shift is part of typing "?" or "/" on many keyboards, but Shift+C is not C.
	if (e.shiftKey && /^\p{L}$/u.test(e.key)) return null;
	return { mod: e.ctrlKey || e.metaKey, key: normalizeKey(e.key) };
}

/** How long the second key of "G B" may take. */
export const SEQUENCE_TIMEOUT = 1500;

export interface Step<T> {
	/** The shortcut that is complete now. */
	match?: T;
	/** The keys so far, when they are the beginning of a longer shortcut. */
	pending: string[];
}

/** One key further: `pending` are the keys pressed before it. Later entries win over earlier ones. */
export function advance<T extends { keys: string }>(
	pending: readonly string[],
	input: { mod: boolean; key: string },
	entries: readonly T[]
): Step<T> {
	const attempt = (sequence: string[]): Step<T> | null => {
		let match: T | undefined;
		let begins = false;
		for (const entry of entries) {
			const p = parseKeys(entry.keys);
			if (p.mod !== input.mod) continue;
			if (!sequence.every((k, i) => p.sequence[i] === k)) continue;
			if (p.sequence.length === sequence.length) match = entry;
			else begins = true;
		}
		if (match) return { match, pending: [] };
		return begins ? { pending: sequence } : null;
	};
	// "G C": not a shortcut, and the C is not one either; it was meant as the second key.
	if (pending.length > 0) return attempt([...pending, input.key]) ?? { pending: [] };
	return attempt([input.key]) ?? { pending: [] };
}

const NOT_TEXT = ['checkbox', 'radio', 'button', 'submit', 'reset', 'range', 'color', 'file'];

/** True when the key belongs to the element: text fields, and lists that jump to a typed letter. */
export function takesText(target: EventTarget | null): boolean {
	if (!(target instanceof Element)) return false;
	const el = target.closest(
		'input, textarea, select, [contenteditable], [role=textbox], [role=combobox], [role=listbox], [role=menu], [role=slider], [data-shortcuts=off]'
	);
	if (!el) return false;
	if (el instanceof HTMLInputElement) return !NOT_TEXT.includes(el.type);
	return el.getAttribute('contenteditable') !== 'false';
}

/**
 * What lies over the page right now. `modal`: a dialog, menu or popover has the keys, no shortcut
 * may fire. The task panel is a dialog too, but one works "through" it: `panel`.
 */
export function overlay(
	panelOpen: boolean,
	root: ParentNode = document
): 'none' | 'panel' | 'modal' {
	const open = root.querySelectorAll(
		'[role=dialog][data-state=open], [role=alertdialog][data-state=open], [role=menu][data-state=open], [role=listbox][data-state=open], [data-popover-content][data-state=open]'
	);
	if (open.length === 0) return 'none';
	return panelOpen && open.length === 1 && open[0].matches('[role=dialog]') ? 'panel' : 'modal';
}

/**
 * A card of the board that was picked up with the keyboard (its slot is marked): the board has
 * the keys until it is dropped.
 */
export function carrying(root: ParentNode = document): boolean {
	return root.querySelector('[data-flip=slot]') !== null;
}
