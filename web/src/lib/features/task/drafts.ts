/**
 * Texts that were typed but not saved, kept in the browser so that closing the panel, a reload or
 * a lost session does not lose them. One draft per user, task and field.
 */
import type { Id } from '$lib/api';
import { session } from '$lib/stores/session.svelte';

export interface Draft {
	text: string;
	/** The saved text the draft was started from, to notice that someone else changed it. */
	base: string;
	at: number;
}

const PREFIX = 'bee.draft.';
const MAX_AGE = 30 * 86_400_000;

const name = (taskId: Id, field: string) => `${PREFIX}${session.ownerId}.${taskId}.${field}`;

export function readDraft(taskId: Id, field: string): Draft | null {
	try {
		const raw = localStorage.getItem(name(taskId, field));
		if (!raw) return null;
		const draft = JSON.parse(raw) as Draft;
		if (typeof draft.text !== 'string' || Date.now() - draft.at > MAX_AGE) {
			dropDraft(taskId, field);
			return null;
		}
		return { text: draft.text, base: String(draft.base ?? ''), at: draft.at };
	} catch {
		return null;
	}
}

/** Remember the text; one that equals what is saved is no draft. */
export function keepDraft(taskId: Id, field: string, text: string, base = ''): void {
	if (text === base || !text.trim()) return dropDraft(taskId, field);
	try {
		const draft: Draft = { text, base, at: Date.now() };
		localStorage.setItem(name(taskId, field), JSON.stringify(draft));
	} catch {
		// storage full or blocked: the text still lives in the open editor
	}
}

export function dropDraft(taskId: Id, field: string): void {
	try {
		localStorage.removeItem(name(taskId, field));
	} catch {
		// nothing was kept then
	}
}

/** Throw away drafts nobody came back for. */
export function sweepDrafts(now = Date.now()): void {
	try {
		for (const key of Object.keys(localStorage)) {
			if (!key.startsWith(PREFIX)) continue;
			const draft = JSON.parse(localStorage.getItem(key) ?? '{}') as Partial<Draft>;
			if (!draft.at || now - draft.at > MAX_AGE) localStorage.removeItem(key);
		}
	} catch {
		// not important
	}
}
