import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { setUrl } from '../../../test/app-mocks';
import NotificationSection from './NotificationSection.svelte';
import {
	allZones,
	browserTimezone,
	clockIn,
	digestSentence,
	digestTimes,
	findZones,
	nextDigest,
	weekdayName
} from './schedule';
import { setLocale, settings } from './settings.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
beforeEach(async () => {
	localStorage.clear();
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	localStorage.clear();
	toast.clear();
	setUrl('/settings');
	await session.load(true);
});

const plan = (over = {}) => ({
	digest: 'weekly' as const,
	digest_time: '07:00',
	digest_weekday: 1,
	timezone: 'Europe/Berlin',
	...over
});
// Wednesday, 23 December 2026, 14:20 in Berlin.
const now = new Date('2026-12-23T13:20:00Z');

describe('the next summary', () => {
	it.each([
		[plan(), '2026-12-28', 5],
		[plan({ digest_weekday: 3 }), '2026-12-30', 7],
		[plan({ digest_weekday: 3, digest_time: '18:30' }), '2026-12-23', 0],
		[plan({ digest_weekday: 7 }), '2026-12-27', 4],
		[plan({ digest: 'daily' }), '2026-12-24', 1],
		[plan({ digest: 'daily', digest_time: '15:00' }), '2026-12-23', 0],
		// Already Thursday in Auckland.
		[plan({ digest: 'daily', timezone: 'Pacific/Auckland' }), '2026-12-24', 0]
	])('%o', (s, date, days) => {
		expect(nextDigest(s, now)).toEqual({ date, days });
	});

	it('is none when switched off', () => {
		expect(nextDigest(plan({ digest: 'off' }), now)).toBeNull();
	});

	it('reads as a sentence in both languages', () => {
		i18n.set('de');
		expect(digestSentence(plan(), now)).toBe('Jeden Montag um 7:00 Uhr, das nächste Mal am 28.12.');
		expect(digestSentence(plan({ digest: 'daily' }), now)).toBe(
			'Jeden Tag um 7:00 Uhr, das nächste Mal morgen.'
		);
		i18n.set('en');
		expect(digestSentence(plan(), now)).toBe('Every Monday at 7:00, next on 28 December.');
	});

	it('names the days from Monday to Sunday', () => {
		expect([1, 6, 7].map(weekdayName)).toEqual(['Monday', 'Saturday', 'Sunday']);
	});

	it('keeps a time that is not on the half hour', () => {
		expect(digestTimes('07:00')).toHaveLength(48);
		expect(digestTimes('07:10')).toContain('07:10');
	});

	it('knows midnight, and survives an unknown zone', () => {
		expect(clockIn('Europe/Berlin', new Date('2026-12-23T23:05:00Z'))).toEqual({
			date: '2026-12-24',
			time: '00:05'
		});
		expect(clockIn('Mars/Olympus', now).date).toMatch(/^2026-12-2\d$/);
	});
});

describe('time zones', () => {
	it('are found by the German name, without accents, and by region', () => {
		i18n.set('de');
		const zones = allZones('Europe/Berlin');
		expect(findZones(zones, 'wien')[0].value).toBe('Europe/Vienna');
		expect(findZones(zones, 'zurich')[0].value).toBe('Europe/Zurich');
		expect(findZones(zones, 'ber')[0].city).toMatch(/^Ber/);
		expect(findZones(zones, 'europe york')).toEqual([]);
		expect(findZones(zones, 'new york')[0].value).toBe('America/New_York');
	});
});

describe('settings', () => {
	it('tells the server the language and time zone it does not know yet', async () => {
		await settings.start();
		expect(mock.data.settings.locale).toBe('en');
		expect(mock.data.settings.timezone).toBe(browserTimezone());
		expect(settings.saves).toBe(0);
	});

	it('keeps a time zone that was chosen', async () => {
		Object.assign(mock.data.settings, { timezone: 'Asia/Tokyo', initialized: true });
		await settings.start();
		expect(mock.data.settings.timezone).toBe('Asia/Tokyo');
	});

	it('takes the language from the account only where none was chosen', async () => {
		Object.assign(mock.data.settings, { locale: 'de', initialized: true });
		await settings.start();
		expect(i18n.locale).toBe('de');
		i18n.set('en');
		await settings.start();
		expect(i18n.locale).toBe('en');
		expect(mock.data.settings.locale).toBe('de');
	});

	it('stay on the page while they are loaded again, but not for another person', async () => {
		await settings.start();
		const mine = settings.value;
		expect(mine).not.toBeNull();
		const again = settings.start();
		expect(settings.value).toBe(mine);
		await again;
		const other = { ...session.user!, id: session.user!.id + 1 };
		vi.stubGlobal('fetch', (async (input, init) =>
			String(input).endsWith('/me')
				? new Response(JSON.stringify(other), { status: 200 })
				: mock.fetch(input, init)) as typeof fetch);
		await session.load(true);
		const loading = settings.load();
		expect(settings.value).toBeNull();
		await loading;
		expect(settings.value).not.toBeNull();
	});

	it('saves the language with the switch', async () => {
		await settings.start();
		setLocale('de');
		await waitFor(() => expect(mock.data.settings.locale).toBe('de'));
	});

	it('shows a change at once and takes it back when the server refuses', async () => {
		await settings.start();
		vi.stubGlobal('fetch', (async (input, init) =>
			init?.method === 'PATCH'
				? new Response('{"error":{"code":"internal","message":""}}', { status: 500 })
				: mock.fetch(input, init)) as typeof fetch);
		const done = settings.update({ email_delay_minutes: 60 });
		expect(settings.value?.email_delay_minutes).toBe(60);
		expect(await done).toBe(false);
		await waitFor(() => expect(settings.value?.email_delay_minutes).toBe(15));
		expect(toast.items).toHaveLength(1);
	});

	it('keeps the last of several quick changes', async () => {
		await settings.start();
		await Promise.all([
			settings.update({ digest: 'daily' }),
			settings.update({ digest: 'weekly' }),
			settings.update({ digest_weekday: 5 })
		]);
		expect(settings.value).toMatchObject({ digest: 'weekly', digest_weekday: 5 });
		expect(mock.data.settings).toMatchObject({ digest: 'weekly', digest_weekday: 5 });
	});
});

describe('NotificationSection', () => {
	it('says where a test e-mail went, or why not', async () => {
		await settings.start();
		render(NotificationSection, { mine: settings.value! });
		const button = screen.getByRole('button', { name: 'Send a test e-mail' });
		await fireEvent.click(button);
		expect(await screen.findByText(/On its way to maja@example.org/)).toBeInTheDocument();
		mock.data.settings.mail_available = false;
		await fireEvent.click(button);
		expect(await screen.findByText(/That did not work/)).toBeInTheDocument();
	});

	it('shows everything but lets nothing be changed when the server has no mail', async () => {
		mock.data.settings.mail_available = false;
		await settings.start();
		render(NotificationSection, { mine: settings.value! });
		expect(screen.getByText(/cannot send e-mail yet/)).toBeInTheDocument();
		for (const s of screen.getAllByRole('switch')) expect(s).toBeDisabled();
		for (const r of screen.getAllByRole('radio')) expect(r).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Send a test e-mail' })).toBeDisabled();
	});
});
