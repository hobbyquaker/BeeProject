/**
 * How somebody likes to write: "simple" (WYSIWYG) or "markdown" (the source with a preview).
 * One choice for all editors, remembered on this device like the theme. New users start simple.
 */
export type EditorMode = 'simple' | 'markdown';

const STORAGE_KEY = 'bee.editor';

function read(): EditorMode {
	try {
		if (localStorage.getItem(STORAGE_KEY) === 'markdown') return 'markdown';
	} catch {
		// storage blocked
	}
	return 'simple';
}

let mode = $state<EditorMode>(typeof localStorage !== 'undefined' ? read() : 'simple');

// Another tab changed it: every open editor follows.
if (typeof window !== 'undefined') {
	window.addEventListener('storage', (e) => {
		if (e.key === STORAGE_KEY || e.key === null) mode = read();
	});
}

export const editorMode = {
	get current(): EditorMode {
		return mode;
	},
	set(next: EditorMode) {
		mode = next;
		try {
			if (next === 'simple') localStorage.removeItem(STORAGE_KEY);
			else localStorage.setItem(STORAGE_KEY, next);
		} catch {
			// not persisted
		}
	}
};
