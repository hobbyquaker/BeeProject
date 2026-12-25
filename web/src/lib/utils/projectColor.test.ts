import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { PROJECT_COLORS, projectColor } from './projectColor';

describe('projectColor', () => {
	it('is the chosen one, or one that follows from the id', () => {
		expect(projectColor({ id: 3, color: 'rose' })).toBe('rose');
		for (const color of [null, undefined, 'neon'])
			expect(projectColor({ id: 1, color })).toBe(projectColor({ id: 1 }));
	});
	it('gives nine projects in a row nine colours', () => {
		const ids = [11, 12, 13, 14, 15, 16, 17, 18, 19];
		expect(new Set(ids.map((id) => projectColor({ id }))).size).toBe(9);
	});
	it('has a place in the style sheet for every key', () => {
		const css = readFileSync('src/app.css', 'utf8');
		for (const key of PROJECT_COLORS) expect(css).toContain(`[data-project-color='${key}']`);
	});
});
