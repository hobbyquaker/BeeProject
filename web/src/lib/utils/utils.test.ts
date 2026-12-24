import { describe, expect, it } from 'vitest';
import { ApiError } from '$lib/api/http';
import { i18n } from '$lib/i18n/index.svelte';
import { colorForId, initials } from './color';
import { errorMessage } from './errors';
import { isValidProjectKey, parseTaskRef, suggestProjectKey } from './project';

describe('initials and colours', () => {
	it('takes up to two initials', () => {
		expect(initials('Ada Lovelace')).toBe('AL');
		expect(initials('maja')).toBe('M');
		expect(initials('Anna-Lena von Berg')).toBe('AB');
		expect(initials('  ')).toBe('?');
		expect(initials('émile zola')).toBe('ÉZ');
	});

	it('gives the same colour for the same id', () => {
		expect(colorForId(7)).toBe(colorForId(7));
		expect(colorForId(7)).not.toBe(colorForId(8));
	});
});

describe('project keys and task refs', () => {
	it('validates keys', () => {
		expect(isValidProjectKey('BEE')).toBe(true);
		expect(isValidProjectKey('B2')).toBe(true);
		expect(isValidProjectKey('B')).toBe(false);
		expect(isValidProjectKey('2B')).toBe(false);
		expect(isValidProjectKey('TOOLONG')).toBe(false);
		expect(isValidProjectKey('bee')).toBe(false);
	});

	it('suggests a valid key from a name', () => {
		expect(suggestProjectKey('Badezimmer renovieren')).toBe('BR');
		expect(suggestProjectKey('Garten')).toBe('GAR');
		expect(suggestProjectKey('Hochzeit Anna & Ben')).toBe('HAB');
		expect(suggestProjectKey('Küche')).toBe('KUC');
		expect(suggestProjectKey('')).toBe('');
		for (const name of ['X', '2024 Umbau', 'a b c d e f g', 'Ö']) {
			expect(isValidProjectKey(suggestProjectKey(name)), name).toBe(true);
		}
	});

	it('parses task refs', () => {
		expect(parseTaskRef('BEE-42')).toEqual({ key: 'BEE', number: 42 });
		expect(parseTaskRef('bee-42')).toEqual({ key: 'BEE', number: 42 });
		expect(parseTaskRef('BEE42')).toBeNull();
	});
});

describe('errorMessage', () => {
	it('translates API errors by code', () => {
		i18n.set('en');
		expect(errorMessage(new ApiError(403, 'forbidden', 'nope'))).toBe(
			'You are not allowed to do that.'
		);
		i18n.set('de');
		expect(errorMessage(new ApiError(0, 'network', 'x'))).toContain('nicht erreichbar');
		i18n.set('en');
	});

	it('keeps the specific message of validation and conflict errors', () => {
		expect(
			errorMessage(new ApiError(422, 'validation', 'invalid', { title: 'Title is empty' }))
		).toBe('Title is empty');
		expect(errorMessage(new ApiError(409, 'conflict', 'The last owner cannot leave'))).toBe(
			'The last owner cannot leave'
		);
		expect(errorMessage(new Error('plain'))).toBe('plain');
	});
});
