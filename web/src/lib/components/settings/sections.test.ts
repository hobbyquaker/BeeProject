import { describe, expect, it } from 'vitest';
import { sectionOf } from './sections';

describe('sectionOf', () => {
	const of = (path: string, ids = ['general', 'columns', 'labels']) =>
		sectionOf(new URL(path, 'https://bee.example'), ids, { old: 'labels', gone: 'nowhere' });
	it.each([
		['/x', 'general'],
		['/x#columns', 'columns'],
		['/x?section=labels', 'labels'],
		['/x?section=labels#columns', 'columns'],
		['/x?section=labels#nonsense', 'labels'],
		['/x#old', 'labels'],
		['/x#gone', 'general'],
		['/x#toString', 'general']
	])('%s is %s', (path, section) => expect(of(path)).toBe(section));
});
