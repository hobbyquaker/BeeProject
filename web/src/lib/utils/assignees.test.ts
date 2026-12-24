import { beforeEach, describe, expect, it } from 'vitest';
import type { User } from '$lib/api';
import { i18n } from '$lib/i18n/index.svelte';
import { assign, isAssigned, peopleText, sameAssignees, withAssignee } from './assignees';

const user = (id: number, name: string): User => ({ id, name, email: '', avatar_url: null });
const maja = user(1, 'Maja Honig');
const willi = user(2, 'Willi Wabe');
const maja2 = user(3, 'Maja Klee');

beforeEach(() => i18n.set('de'));

describe('assignees', () => {
	it('knows who is on a task', () => {
		const task = { assignees: [maja, willi] };
		expect(isAssigned(task, 2)).toBe(true);
		expect(isAssigned(task, 3)).toBe(false);
		expect(isAssigned(task, null)).toBe(false);
		expect(sameAssignees(task, { assignees: [willi, maja] })).toBe(true);
		expect(sameAssignees(task, { assignees: [maja] })).toBe(false);
	});

	it('adds a person, or replaces who was there when a task is for one person', () => {
		expect(withAssignee({ assignees: [maja] }, willi, true)).toEqual([maja, willi]);
		expect(withAssignee({ assignees: [maja, willi] }, maja, true)).toEqual([willi, maja]);
		expect(withAssignee({ assignees: [maja] }, willi, false)).toEqual([willi]);
		expect(assign([willi, maja])).toEqual([{ assignee_ids: [2, 1] }, { assignees: [willi, maja] }]);
	});

	it('names one in full and several by their first names', () => {
		expect(peopleText([maja])).toBe('Maja Honig');
		expect(peopleText([maja, willi])).toBe('Maja und Willi');
		expect(peopleText([maja, willi, maja2])).toBe('Maja Honig, Willi und Maja Klee');
	});
});
