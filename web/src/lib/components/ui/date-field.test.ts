import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { i18n } from '$lib/i18n/index.svelte';
import DateField from './DateField.svelte';
import DateRangeField from './DateRangeField.svelte';

const field = (name = 'Zieldatum') => screen.getByRole<HTMLInputElement>('combobox', { name });

beforeEach(() => i18n.set('de'));

describe('DateField', () => {
	it('shows the date in the language of the interface', async () => {
		render(DateField, { label: 'Zieldatum', value: '2027-03-07' });
		expect(field().value).toBe('07.03.2027');
		i18n.set('en');
		await waitFor(() => expect(field().value).toBe('7 Mar 2027'));
	});

	it('takes what was typed on Enter and on leaving', async () => {
		const onchange = vi.fn();
		render(DateField, { label: 'Zieldatum', value: '', onchange });
		await userEvent.type(field(), '24.12.2027{Enter}');
		expect(onchange).toHaveBeenLastCalledWith('2027-12-24');
		expect(field().value).toBe('24.12.2027');
		await userEvent.clear(field());
		await fireEvent.blur(field());
		expect(onchange).toHaveBeenLastCalledWith('');
		expect(onchange).toHaveBeenCalledTimes(2);
	});

	it('keeps a text it does not understand, says so and leaves the date alone', async () => {
		const onchange = vi.fn();
		render(DateField, { label: 'Zieldatum', value: '2027-03-07', onchange });
		await userEvent.clear(field());
		await userEvent.type(field(), '31.4.2027{Enter}');
		expect(field().value).toBe('31.4.2027');
		expect(field()).toHaveAttribute('aria-invalid', 'true');
		expect(screen.getByRole('alert')).toHaveTextContent('Diesen Tag gibt es im Kalender nicht.');
		expect(onchange).not.toHaveBeenCalled();
		await userEvent.type(field(), '{Backspace}8');
		expect(screen.queryByRole('alert')).toBeNull();
	});

	it('does not send the form with a text that is not a date', async () => {
		const submit = vi.fn((e: Event) => e.preventDefault());
		const form = document.createElement('form');
		form.addEventListener('submit', submit);
		document.body.append(form);
		render(DateField, { target: form, props: { label: 'Zieldatum' } });
		await userEvent.type(field(), 'irgendwann{Enter}');
		expect(submit).not.toHaveBeenCalled();
		await userEvent.clear(field());
		await userEvent.type(field(), '+3{Enter}');
		expect(submit).toHaveBeenCalledTimes(1);
		form.remove();
	});

	it('drops the text when the form says so', async () => {
		const { rerender } = render(DateField, { label: 'Zieldatum', value: '2027-03-07' });
		await userEvent.clear(field());
		await userEvent.type(field(), 'quatsch{Enter}');
		await rerender({ value: '2027-03-08' });
		expect(field().value).toBe('08.03.2027');
		expect(screen.queryByRole('alert')).toBeNull();
	});

	it('closes only the month on the first Escape', async () => {
		const outer = vi.fn();
		document.body.addEventListener('keydown', outer);
		render(DateField, { label: 'Zieldatum' });
		await userEvent.click(field());
		expect(field()).toHaveAttribute('aria-expanded', 'true');
		await userEvent.keyboard('{Escape}');
		expect(field()).toHaveAttribute('aria-expanded', 'false');
		expect(outer).not.toHaveBeenCalled();
		await userEvent.keyboard('{Escape}');
		expect(outer).toHaveBeenCalledTimes(1);
		document.body.removeEventListener('keydown', outer);
	});

	it('is text, not a greyed field, for somebody who may only look', () => {
		render(DateField, { label: 'Zieldatum', value: '2027-03-07', readonly: true });
		expect(screen.queryByRole('combobox')).toBeNull();
		expect(screen.getByText('Sonntag, 7. März 2027')).toBeInTheDocument();
	});
});

describe('DateRangeField', () => {
	const props = { startLabel: 'Von', endLabel: 'Bis', start: '2027-06-11', end: '2027-06-14' };

	it('takes the end along when the start moves past it', async () => {
		const onchange = vi.fn();
		render(DateRangeField, { ...props, onchange });
		await userEvent.clear(field('Von'));
		await userEvent.type(field('Von'), '20.6.2027{Enter}');
		expect(onchange).toHaveBeenLastCalledWith('2027-06-20', '2027-06-23');
		expect(field('Bis').value).toBe('23.06.2027');
	});

	it('refuses an end before the start', async () => {
		const onchange = vi.fn();
		render(DateRangeField, { ...props, onchange });
		await userEvent.clear(field('Bis'));
		await userEvent.type(field('Bis'), '10.6.2027{Enter}');
		expect(screen.getByRole('alert')).toHaveTextContent('Nicht vor dem 11. Juni 2027.');
		expect(onchange).not.toHaveBeenCalled();
	});
});
