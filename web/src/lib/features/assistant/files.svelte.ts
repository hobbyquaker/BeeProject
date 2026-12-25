/**
 * The files that go with the next message. Each is uploaded as soon as it is chosen, so sending is
 * quick and a file the assistant cannot read is said at once. They wait here, not in the panel:
 * closing it loses nothing.
 */
import { api, isApiError, type AssistantFile } from '$lib/api';
import { errorMessage } from '$lib/utils/errors';
import { assistant } from './assistant.svelte';
import { codeText } from './logic';
import { t } from './messages';

export interface Attached {
	key: number;
	file: File;
	/** A picture, as the browser has it; '' for anything else. */
	preview: string;
	/** How much of it is uploaded, 0 to 1. At 1 the server still looks at it. */
	progress: number;
	/** The server has it. */
	done: AssistantFile | null;
	error: string;
}

/** What the desktop's dialog offers. Another file can still be dropped, and is judged by the server. */
export const PICTURES = 'image/jpeg,image/png,image/webp,image/gif';
/** Without a picture among them an iPhone opens its files at once instead of asking once more. */
export const DOCUMENTS =
	'application/pdf,text/plain,text/markdown,text/csv,application/json,.pdf,.txt,.md,.csv,.json';

let list = $state.raw<Attached[]>([]);
let next = 0;
const running = new Map<number, AbortController>();

function change(key: number, what: Partial<Attached>) {
	list = list.map((a) => (a.key === key ? { ...a, ...what } : a));
}
function forget(a: Attached) {
	if (a.preview) URL.revokeObjectURL(a.preview);
	running.get(a.key)?.abort();
	running.delete(a.key);
}

function why(e: unknown): string {
	if (isApiError(e, 'too_large'))
		return t('file.tooLarge', { mb: assistant.status?.max_file_mb ?? 0 });
	if (!isApiError(e) || e.status === 0) return errorMessage(e);
	return codeText(e.code) ?? errorMessage(e);
}

async function send(key: number, file: File) {
	const limit = assistant.status?.max_file_mb ?? 0;
	if (limit && file.size > limit * 1024 * 1024)
		return change(key, { error: t('file.tooLarge', { mb: limit }) });
	const ctl = new AbortController();
	running.set(key, ctl);
	try {
		const done = await api.assistant.attach(
			file,
			(progress) => change(key, { progress }),
			ctl.signal
		);
		if (ctl.signal.aborted) void api.assistant.detach(done.id).catch(() => {});
		else change(key, { done, progress: 1 });
	} catch (e) {
		if (!ctl.signal.aborted) change(key, { error: why(e) });
	} finally {
		running.delete(key);
	}
}

export const files = {
	get list() {
		return list;
	},
	/** Files can go with a message: the assistant is there and its model reads them. */
	get possible(): boolean {
		return (assistant.status?.attachments?.length ?? 0) > 0;
	},
	get uploading(): boolean {
		return list.some((a) => !a.done && !a.error);
	},
	/** Those that can be sent. */
	get ready(): AssistantFile[] {
		return list.flatMap((a) => (a.done ? [a.done] : []));
	},
	add(chosen: Iterable<File> | null | undefined) {
		if (!chosen || !files.possible) return;
		const max = assistant.status?.max_files ?? 0;
		let room = max - list.filter((a) => !a.error).length;
		for (const file of chosen) {
			const full = room-- <= 0;
			const preview = !full && PICTURES.includes(file.type || '-') ? URL.createObjectURL(file) : '';
			const error = full ? t('file.tooMany', { count: max }) : '';
			const key = next++;
			list = [...list, { key, file, preview, progress: 0, done: null, error }];
			if (!full) void send(key, file);
		}
	},
	remove(key: number) {
		const a = list.find((x) => x.key === key);
		if (!a) return;
		forget(a);
		list = list.filter((x) => x.key !== key);
		// What stays by accident is swept by the server after a day.
		if (a.done) void api.assistant.detach(a.done.id).catch(() => {});
	},
	/** These went with a message; what was wrong goes too, what came since stays. */
	sent(ids: readonly string[]) {
		const gone = list.filter((a) => a.error || (a.done && ids.includes(a.done.id)));
		gone.forEach(forget);
		list = list.filter((a) => !gone.includes(a));
	},
	/** Somebody else signs in. */
	clear() {
		list.forEach(forget);
		list = [];
	}
};
