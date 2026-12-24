/**
 * Wiki pages in the palette. The API is there since task 31; the pages to go to come with task 33,
 * and everything here switches itself on as soon as its route exists.
 */
import { BookText, FilePlus } from '@lucide/svelte';
import { http } from '$lib/api/http';
import { highlight } from './match';
import { t } from './messages';
import type { Command, PaletteItem, PaletteSource } from './sources.svelte';

/** Is there a route under /wiki in this build? */
export const hasWiki =
	Object.keys(import.meta.glob('/src/routes/**/wiki/**/+page.svelte')).length > 0;

interface Hit {
	path: string;
	title: string;
	/** Plain text; what matched stands between U+0002 and U+0003. */
	snippet: string;
}

/** Cut a snippet of the server into plain and highlighted pieces. */
export function snippetPieces(snippet: string): { text: string; hit: boolean }[] {
	const out: { text: string; hit: boolean }[] = [];
	let hit = false;
	for (const ch of snippet.replace(/\s+/g, ' ')) {
		if (ch === '\u0002') hit = true;
		else if (ch === '\u0003') hit = false;
		else if (out.at(-1)?.hit === hit) out.at(-1)!.text += ch;
		else out.push({ text: ch, hit });
	}
	return out;
}

const pageItem = (path: string, title: string): PaletteItem => ({
	id: `wiki:${path}`,
	label: title,
	icon: BookText,
	href: `/wiki/${path}`,
	recent: { kind: 'wiki', id: path, label: title }
});

export const wikiSource: PaletteSource = {
	id: 'wiki',
	label: () => t('group.wiki'),
	async search(query, { signal }) {
		const hits = await http.get<Hit[]>('/wiki/search', { query: { q: query, limit: 6 }, signal });
		return hits.map((h) => ({
			...pageItem(h.path, h.title),
			ranges: highlight(query, h.title),
			detail: snippetPieces(h.snippet)
		}));
	},
	recall: (entry) => pageItem(entry.id, entry.label)
};

export const wikiCommands = (): Command[] => [
	{
		id: 'cmd:new-wiki-page',
		section: 'actions',
		label: t('cmd.newPage'),
		icon: FilePlus,
		keywords: 'wiki seite page neu anlegen notiz note anleitung',
		href: '/wiki?new'
	},
	{
		id: 'cmd:wiki',
		section: 'go',
		label: t('cmd.wiki'),
		icon: BookText,
		shortcut: 'G W',
		keywords: 'wissen notizen handbuch pages seiten bookstack docs',
		href: '/wiki'
	}
];
