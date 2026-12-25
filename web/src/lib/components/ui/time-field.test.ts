import { fireEvent, render, screen } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '$lib/i18n/index.svelte';
import { readTime } from './time-input';
import TimeField from './TimeField.svelte';

describe('a time as people type it', () => {
	it.each([
		['14:30', '14:30'],
		['14.30', '14:30'],
		['14 30', '14:30'],
		['1430', '14:30'],
		['930', '09:30'],
		['8', '08:00'],
		['08', '08:00'],
		[' 14 Uhr ', '14:00'],
		['14:30 Uhr', '14:30'],
		['14 Uhr 30', '14:30'],
		['14h', '14:00'],
		['14h30', '14:30'],
		['2 pm', '14:00'],
		['2:15pm', '14:15'],
		['12 am', '00:00'],
		['12 p.m.', '12:00'],
		['0:00', '00:00'],
		['', ''],
		['  ', '']
	])('"%s" is %s', (text, time) => expect(readTime(text)).toBe(time));
	it.each(['24:00', '12:60', '25', 'mittags', '14:3', 'Uhr', '13 pm', '12345', '8-12'])(
		'"%s" is none',
		(text) => expect(readTime(text)).toBeNull()
	);
});

describe('TimeField', () => {
	beforeEach(() => i18n.set('de'));
	const field = () => screen.getByRole<HTMLInputElement>('textbox', { name: 'Uhrzeit' });

	it('takes what was typed on leaving and on Enter, and can be emptied', async () => {
		render(TimeField, { label: 'Uhrzeit', value: '' });
		await userEvent.type(field(), '14');
		expect(field().value).toBe('14');
		await fireEvent.blur(field());
		expect(field().value).toBe('14:00');
		await userEvent.clear(field());
		await userEvent.type(field(), '8.30{Enter}');
		expect(field().value).toBe('08:30');
		await userEvent.clear(field());
		await fireEvent.blur(field());
		expect(field().value).toBe('');
	});

	it('keeps a text that is no time, says so and does not send the form', async () => {
		const submit = vi.fn((e: Event) => e.preventDefault());
		const form = document.createElement('form');
		form.addEventListener('submit', submit);
		document.body.append(form);
		render(TimeField, { target: form, props: { label: 'Uhrzeit' } });
		await userEvent.type(field(), 'mittags{Enter}');
		expect(submit).not.toHaveBeenCalled();
		expect(field().value).toBe('mittags');
		expect(field()).toHaveAttribute('aria-invalid', 'true');
		expect(screen.getByRole('alert')).toHaveTextContent('Das ist keine Uhrzeit.');
		await userEvent.clear(field());
		expect(screen.queryByRole('alert')).toBeNull();
		await userEvent.type(field(), '12{Enter}');
		expect(submit).toHaveBeenCalledTimes(1);
		form.remove();
	});
});
