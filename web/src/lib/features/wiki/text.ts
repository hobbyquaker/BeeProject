/** Small texts of the wiki: search snippets, what a change did, links. */
import type { WikiPageRef, WikiRevision, WikiChange } from '$lib/api';
import { t } from './messages';

/** A search snippet in pieces; the server marks the matches with U+0002 and U+0003. */
export function snippetParts(snippet: string): { text: string; hit: boolean }[] {
	const [plain, ...marked] = snippet.split('\u0002');
	return [
		{ text: plain, hit: false },
		...marked.flatMap((piece) => {
			const [hit, ...rest] = piece.split('\u0003');
			return [
				{ text: hit, hit: true },
				{ text: rest.join(''), hit: false }
			];
		})
	].filter((p) => p.text);
}

/** Mark the words of a query in a title, which the server sends without marks. */
export function titleParts(title: string, query: string): { text: string; hit: boolean }[] {
	const words = query
		.split(/[^\p{L}\p{N}]+/u)
		.filter(Boolean)
		.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
	if (!words.length) return [{ text: title, hit: false }];
	return title
		.split(new RegExp(`(${words.join('|')})`, 'giu'))
		.map((text, i) => ({ text, hit: i % 2 === 1 }))
		.filter((p) => p.text);
}

export const authorName = (r: WikiRevision) => r.author?.name ?? r.author_name;

/** What a commit did to a page, in the reader's language, or in its author's own words. */
export function changeText(r: WikiRevision, change: WikiChange): string {
	return r.automatic ? t(`change.${change}`) : r.message;
}

export const pageHref = (path: string, query = '') => `/wiki/${path}${query ? `?${query}` : ''}`;
/** The form for a new page. `/wiki?new` is also where the command palette leads. */
export const newPageHref = (parent = '', title = '') => {
	const q = new URLSearchParams();
	if (parent) q.set('parent', parent);
	if (title) q.set('title', title);
	const s = q.toString();
	return '/wiki?new' + (s ? `&${s}` : '');
};
export const SEARCH_HREF = '/wiki/_search';
/** Whether an address shows the editor, for a page or for a new one. */
export const isWriting = (url: { searchParams: Pick<URLSearchParams, 'has'> }) =>
	url.searchParams.has('edit') || url.searchParams.has('new');
export const printHref = (path = '', subtree = false) => {
	const q = new URLSearchParams();
	if (path) q.set('path', path);
	if (subtree) q.set('subtree', '1');
	return `/wiki/_print?${q}`;
};

/** The markdown that shows an uploaded file: the picture, or a link for anything else. */
export function mediaMarkdown(m: { url: string; filename: string; is_image: boolean }): string {
	const name = m.is_image ? m.filename.replace(/\.[^.]+$/, '') || m.filename : m.filename;
	return `${m.is_image ? '!' : ''}[${name.replace(/[\\[\]`]/g, '\\$&')}](${m.url})`;
}

/** The beginning of a paragraph's text, to find it again in the editor. */
export const blockText = (el: Element): string =>
	(el.textContent ?? '').replace(/\s+/g, '').slice(0, 60);

export const pathText = (crumbs: readonly WikiPageRef[]) => crumbs.map((c) => c.title).join(' › ');
