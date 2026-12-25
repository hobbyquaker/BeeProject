import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { LOCALES } from '$lib/i18n/index.svelte';
import { guideFile, readGuide } from './guide';

const folder = (locale: string) => `../docs/guide/${locale}`;
const pages = (locale: string) =>
	readdirSync(folder(locale))
		.filter((f) => f.endsWith('.md'))
		.sort();
const pictures = (locale: string) => readdirSync(`${folder(locale)}/img`).sort();

describe('the guide', () => {
	it('has the same pages and pictures in every language', () => {
		for (const locale of LOCALES) {
			expect(pages(locale)).toEqual(pages('en'));
			expect(pictures(locale)).toEqual(pictures('en'));
		}
	});

	it.each(LOCALES)('leads to pages and pictures that exist: %s', (locale) => {
		const used = new Set<string>();
		const linked = new Set<string>();
		for (const file of pages(locale)) {
			const page = readGuide(readFileSync(`${folder(locale)}/${file}`, 'utf8'), locale);
			expect(page, file).not.toBeNull();
			expect(page!.body, file).toMatch(/^!\[/); // a picture first
			for (const [, alt, target] of page!.body.matchAll(/!?\[([^\]]*)\]\(([^)]+)\)/g)) {
				expect(alt, `${file}: ${target}`).not.toBe('');
				if (target.startsWith('/guide/')) {
					expect(existsSync('../docs' + target), `${file}: ${target}`).toBe(true);
					used.add(target.split('/').pop()!);
				} else {
					const [, name] = /^\/help(?:\/(.+))?$/.exec(target) ?? [null, 'not a help page'];
					expect(existsSync('../docs' + guideFile(locale, name)), `${file}: ${target}`).toBe(true);
					linked.add(name ?? 'README');
				}
			}
		}
		expect([...used].sort()).toEqual(pictures(locale)); // none left over
		expect([...linked].sort()).toEqual(
			pages(locale)
				.map((f) => f.slice(0, -3))
				.sort()
		);
	});

	it('takes only names of pages', () => {
		expect(guideFile('de', undefined)).toBe('/guide/de/README.md');
		expect(guideFile('en', 'board')).toBe('/guide/en/board.md');
		expect(guideFile('en', '../de/board')).toBeNull();
		expect(readGuide('<!doctype html><html></html>', 'en')).toBeNull();
	});
});
