import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '$lib/api';
import { createMock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import CalendarSection from './CalendarSection.svelte';
import { calendar, takesWebcal, webcal } from './calendar.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

beforeEach(async () => {
	vi.stubGlobal('fetch', createMock().fetch);
	i18n.set('en');
	await session.load(true);
	await calendar.load();
});

describe('the calendar link', () => {
	it('is offered as webcal on Apple devices only', () => {
		expect(webcal('https://bee.example.org/calendar/x.ics')).toBe(
			'webcal://bee.example.org/calendar/x.ics'
		);
		expect(takesWebcal('Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)')).toBe(true);
		expect(takesWebcal('Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)')).toBe(true);
		expect(takesWebcal('Mozilla/5.0 (Linux; Android 16)')).toBe(false);
		expect(takesWebcal('Mozilla/5.0 (Windows NT 10.0; Win64; x64)')).toBe(false);
	});

	it('is made with one button, shown, and what it shows can be chosen', async () => {
		render(CalendarSection);
		await fireEvent.click(await screen.findByRole('button', { name: 'Create calendar link' }));
		const field = await screen.findByLabelText<HTMLInputElement>('Your calendar link');
		expect(field.value).toMatch(/^https:\/\/bee\.example\.org\/calendar\/.+\.ics$/);
		expect(screen.queryByRole('link', { name: 'Add to calendar' })).toBeNull();
		await fireEvent.click(screen.getByRole('switch', { name: /Other people/ }));
		await waitFor(async () => expect((await api.calendar.get()).feed?.all_tasks).toBe(true));
	});

	it('is forgotten when another device has made a new one', async () => {
		await calendar.create();
		await calendar.load();
		expect(calendar.url).not.toBeNull();
		await new Promise((r) => setTimeout(r, 5));
		await api.calendar.create();
		await calendar.load();
		expect(calendar.url).toBeNull();
		expect(calendar.feed).not.toBeNull();
	});
});
