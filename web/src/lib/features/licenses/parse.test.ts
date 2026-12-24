import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { importedByCss, packageOf } from '../../../../bundled-packages';
import { parseLicenses } from './parse';

describe('the licence document', () => {
	it('is read as the server has it', () => {
		const text = readFileSync('../internal/licenses/THIRD-PARTY-LICENSES.txt', 'utf8');
		const entries = parseLicenses(text)!;
		expect(entries[0]).toMatchObject({
			parts: [{ name: 'BeeProject (this program)', source: null }],
			license: 'AGPL-3.0-only'
		});
		const parts = entries.slice(1).flatMap((e) => e.parts);
		// As many as its own summary counts, each with an address, none without a text.
		const counted = [...text.split('='.repeat(80))[0].matchAll(/^ +(\d+) {2}/gm)];
		expect(parts).toHaveLength(counted.reduce((sum, m) => sum + Number(m[1]), 0));
		expect(parts.filter((p) => !p.source || !/ \(.+\)$/.test(p.name))).toEqual([]);
		expect(entries.filter((e) => e.text.length < 200)).toEqual([]);
	});
	it('is not made up from something else', () => {
		expect(parseLicenses('<!doctype html><html></html>')).toBeNull();
		expect(parseLicenses(`x\n${'='.repeat(80)}\nno licence line\n`)).toBeNull();
	});
});

describe('the packages in the bundle', () => {
	it('are the innermost folder of a module', () => {
		const of = (id: string) => packageOf(id, '/src/web');
		expect(of('/src/web/node_modules/svelte/src/index.js?v=1')).toBe('node_modules/svelte');
		expect(of('/src/web/node_modules/a/node_modules/@b/c/x.js')).toBe(
			'node_modules/a/node_modules/@b/c'
		);
		expect(of('\0vite/preload-helper.js')).toBe('node_modules/vite');
		expect(of('/src/web/src/app.css')).toBeNull();
	});
	it('include what a style sheet takes in', () => {
		const css = `@import 'tailwindcss';\n@import "@fonts/figtree/index.css";\n@import './own.css';\n@import url('https://x.example/a.css');\n@plugin 'typo/plugin';`;
		expect(importedByCss(css)).toEqual(['tailwindcss', '@fonts/figtree', 'typo']);
	});
});
