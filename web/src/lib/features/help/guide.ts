/**
 * The illustrated guide (`docs/guide` of the repository). Its pages are written so that they also
 * read on the repository's site, with links from file to file; here those lead to the help pages
 * and to where the server has the pictures.
 */
import type { Locale } from '$lib/i18n/index.svelte';

const PAGE = /^[a-z][a-z0-9-]*$/;

/** The address of a page's text, or null for something that cannot be one. */
export function guideFile(locale: Locale, page: string | undefined): string | null {
	if (page && !PAGE.test(page)) return null;
	return `/guide/${locale}/${page ?? 'README'}.md`;
}

/** Splits a page into its title (the first heading) and the rest, with the links as they are here. */
export function readGuide(text: string, locale: Locale): { title: string; body: string } | null {
	const [, title, rest] = /^# (.+)\n([\s\S]*)$/.exec(text.replaceAll('\r\n', '\n')) ?? [];
	if (!title) return null; // e.g. the page a proxy sent instead
	const body = rest
		.replaceAll('](img/', `](/guide/${locale}/img/`)
		.replaceAll('](README.md)', '](/help)')
		.replace(/\]\(([a-z][a-z0-9-]*)\.md\)/g, '](/help/$1)');
	return { title, body: body.trim() };
}
