/**
 * What somebody wrote in a page and has not saved, kept in the browser: leaving the page, a reload
 * or a dead battery loses nothing. One draft per user and page, and one for a new page.
 */
import { session } from '$lib/stores/session.svelte';

export interface PageDraft {
	title: string;
	body: string;
	note: string;
	/** What the editing started from, to save against and to compare with. */
	base: { revision: string; title: string; body: string } | null;
	/** For a new page: where it goes. */
	parent?: string;
	at: number;
}

const PREFIX = 'bee.wiki.draft.';
const MAX_AGE = 60 * 86_400_000;
/** The draft of a page that does not exist yet. No slug starts with an underscore. */
export const NEW_PAGE = '_new';

const key = (path: string) => `${PREFIX}${session.ownerId}.${path}`;

export function readDraft(path: string): PageDraft | null {
	try {
		const draft = JSON.parse(localStorage.getItem(key(path)) ?? 'null') as PageDraft | null;
		if (!draft || typeof draft.body !== 'string' || typeof draft.title !== 'string') return null;
		if (Date.now() - draft.at > MAX_AGE) {
			dropDraft(path);
			return null;
		}
		return draft;
	} catch {
		return null;
	}
}

/** Returns whether it could be kept (the storage may be full or blocked). */
export function keepDraft(path: string, draft: Omit<PageDraft, 'at'>): boolean {
	try {
		localStorage.setItem(key(path), JSON.stringify({ ...draft, at: Date.now() }));
		return true;
	} catch {
		return false;
	}
}

export function dropDraft(path: string): void {
	try {
		localStorage.removeItem(key(path));
	} catch {
		// then nothing was kept either
	}
}

/** The page has a new path: its draft goes along. */
export function moveDraft(from: string, to: string): void {
	const draft = readDraft(from);
	if (!draft || from === to) return;
	if (!readDraft(to)) keepDraft(to, draft);
	dropDraft(from);
}
