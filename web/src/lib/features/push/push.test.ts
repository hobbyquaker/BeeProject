import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { UserSettings } from '$lib/api';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import { pathOf, pickWindow, shownFor } from '../../../service-worker/push';
import { goto } from '../../../test/app-mocks';
import { deviceName, obstacle } from './device';
import { followNotifications } from './open';
import { push } from './push.svelte';
import PushCard from './PushCard.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

const UA = {
	iphone:
		'Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1',
	mac: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15',
	android:
		'Mozilla/5.0 (Linux; Android 15) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36',
	edge: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0',
	firefox: 'Mozilla/5.0 (X11; Linux x86_64; rv:143.0) Gecko/20100101 Firefox/143.0'
};
const on = (userAgent: string, over = {}) => ({
	userAgent,
	touchPoints: 0,
	standalone: false,
	secure: true,
	capable: true,
	...over
});

describe('where it works', () => {
	it.each([
		['Chrome on Android', on(UA.android), null],
		['an iPhone in a tab', on(UA.iphone, { capable: false }), 'home-screen'],
		['an iPhone from the home screen', on(UA.iphone, { standalone: true }), null],
		['an old iPhone', on(UA.iphone, { standalone: true, capable: false }), 'unsupported'],
		['an iPad in a tab', on(UA.mac, { touchPoints: 5, capable: false }), 'home-screen'],
		['Safari on a Mac', on(UA.mac), null],
		['http in the local network', on(UA.android, { secure: false, capable: false }), 'insecure'],
		['a browser without push', on(UA.firefox, { capable: false }), 'unsupported']
	])('%s', (_, where, want) => expect(obstacle(where)).toBe(want));

	it('names the device', () => {
		expect(deviceName(on(UA.iphone))).toBe('iPhone');
		expect(deviceName(on(UA.mac, { touchPoints: 5 }))).toBe('iPad');
		expect(deviceName(on(UA.mac))).toBe('Safari, Mac');
		expect(deviceName(on(UA.android))).toBe('Chrome, Android');
		expect(deviceName(on(UA.edge))).toBe('Edge, Windows');
		expect(deviceName(on(UA.firefox))).toBe('Firefox, Linux');
		expect(deviceName(on('something'))).toBe('Browser');
	});
});

describe('the worker', () => {
	it('shows what the server says', () => {
		const message = {
			web_push: 8030,
			notification: {
				title: 'Bad: Fliesen',
				body: 'Olga hat kommentiert',
				lang: 'de',
				tag: 'n7',
				navigate: 'https://bee.example.org/t/BAD-7'
			}
		};
		expect(shownFor(JSON.stringify(message))).toEqual({
			title: 'Bad: Fliesen',
			options: {
				body: 'Olga hat kommentiert',
				lang: 'de',
				tag: 'n7',
				icon: '/icon-192.png',
				data: { path: '/t/BAD-7' }
			}
		});
	});
	it.each([undefined, '', 'null', '[]', '{"notification":{"title":7}}'])(
		'shows something for %j',
		(m) =>
			expect(shownFor(m)).toMatchObject({ title: 'BeeProject', options: { data: { path: '/' } } })
	);
	it('stays in the app', () => {
		expect(pathOf('https://elsewhere.example.org/a?b#c')).toBe('/a?b#c');
		expect(pathOf('javascript:alert(1)')).not.toMatch(/^javascript/);
	});
	it('takes the window in use', () => {
		const w = (focused: boolean, visibilityState: string) => ({ focused, visibilityState });
		const [hidden, visible, focused] = [
			w(false, 'hidden'),
			w(false, 'visible'),
			w(true, 'visible')
		];
		expect(pickWindow([hidden, visible, focused])).toBe(focused);
		expect(pickWindow([hidden, visible])).toBe(visible);
		expect(pickWindow([hidden])).toBe(hidden);
		expect(pickWindow([])).toBeUndefined();
	});
});

/** A browser with a push service: what it asks and holds. */
function browser(answer: NotificationPermission = 'granted') {
	const state = {
		subscription: null as null | Record<string, unknown>,
		permission: 'default',
		asked: 0
	};
	const registration = {
		pushManager: {
			getSubscription: async () => state.subscription,
			subscribe: vi.fn(async () => {
				state.asked++;
				state.permission = answer;
				if (answer !== 'granted') throw new DOMException('no', 'NotAllowedError');
				return (state.subscription = {
					endpoint: 'https://push.example.org/1',
					toJSON: () => ({
						endpoint: 'https://push.example.org/1',
						keys: { p256dh: 'p', auth: 'a' }
					}),
					unsubscribe: async () => {
						state.subscription = null;
						return true;
					}
				});
			})
		}
	};
	const messages = new EventTarget();
	vi.stubGlobal('navigator', {
		userAgent: UA.android,
		maxTouchPoints: 5,
		languages: ['en'],
		serviceWorker: Object.assign(messages, {
			getRegistration: async () => registration,
			ready: Promise.resolve(registration)
		})
	});
	vi.stubGlobal('PushManager', class {});
	vi.stubGlobal('Notification', {
		get permission() {
			return state.permission;
		}
	});
	vi.stubGlobal('isSecureContext', true);
	return { state, registration, messages };
}

let mock: Mock;
const settings = () => mock.data.settings as UserSettings;
beforeEach(async () => {
	localStorage.clear();
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	await session.load(true);
	await push.leave();
});
const toggle = () => screen.findByRole('switch', { name: /Notify me on this device/ });

describe('the settings', () => {
	it('ask only when switched on, test, and switch off', async () => {
		const { state } = browser();
		render(PushCard, { mine: settings() });
		await waitFor(async () => expect(await toggle()).toBeEnabled());
		expect(state.asked).toBe(0);
		expect(screen.queryByText('Notify me when')).toBeNull();

		await fireEvent.click(await toggle());
		await waitFor(() => expect(mock.data.devices).toHaveLength(1));
		expect(mock.data.devices[0].name).toBe('Chrome, Android');
		await waitFor(async () => expect(await toggle()).toBeChecked());
		expect(screen.getByText('Notify me when')).toBeVisible();
		expect(screen.queryByText('Your other devices')).toBeNull();

		await fireEvent.click(screen.getByRole('button', { name: 'Send a test' }));
		expect(await screen.findByText(/^Sent\./)).toBeVisible();

		await fireEvent.click(await toggle());
		await waitFor(() => expect(mock.data.devices).toHaveLength(0));
		await waitFor(() => expect(state.subscription).toBeNull());
	});

	it('subscribe right in the tap', async () => {
		const { registration } = browser();
		await push.load();
		void push.turnOn();
		expect(registration.pushManager.subscribe).toHaveBeenCalledOnce(); // before anything was waited for
	});

	it('say what to do after a no', async () => {
		browser('denied');
		render(PushCard, { mine: settings() });
		await waitFor(async () => expect(await toggle()).toBeEnabled());
		await fireEvent.click(await toggle());
		expect(await screen.findByText(/are blocked here/)).toBeVisible();
		expect(screen.queryByRole('switch', { name: /on this device/ })).toBeNull();
	});

	it('leave the switch off when the question was closed', async () => {
		browser('default');
		render(PushCard, { mine: settings() });
		await waitFor(async () => expect(await toggle()).toBeEnabled());
		await fireEvent.click(await toggle());
		expect(await screen.findByText(/Without your permission/)).toBeVisible();
		expect(await toggle()).not.toBeChecked();
	});

	it('list the other devices, with a way to end them', async () => {
		browser();
		const at = new Date().toISOString();
		mock.data.devices.push({ id: 900, name: 'iPad', created_at: at, seen_at: at, endpoint: 'x' });
		render(PushCard, { mine: settings() });
		const row = (await screen.findByText('iPad')).closest('li')!;
		await fireEvent.click(
			within(row).getByRole('button', { name: 'No more notifications on iPad' })
		);
		await waitFor(() => expect(screen.queryByText('iPad')).toBeNull());
		expect(mock.data.devices).toHaveLength(0);
	});
});

describe('opening the app', () => {
	it('ends what the server does not know any more', async () => {
		const { state } = browser();
		await push.load();
		await push.turnOn();
		await push.start();
		expect(state.subscription).not.toBeNull();
		mock.data.devices.length = 0; // removed on another device, or somebody else signed in
		await push.start();
		expect(state.subscription).toBeNull();
	});

	it('goes where a tapped notification points, and nowhere else', () => {
		const { messages } = browser();
		const stop = followNotifications();
		const say = (data: unknown) => messages.dispatchEvent(new MessageEvent('message', { data }));
		goto.mockClear();
		say({ type: 'bee.open', path: '//example.org' });
		say({ type: 'bee.open', path: 'https://example.org' });
		say({ type: 'other', path: '/t/BAD-7' });
		say(null);
		expect(goto).not.toHaveBeenCalled();
		say({ type: 'bee.open', path: '/t/BAD-7' });
		expect(goto).toHaveBeenCalledExactlyOnceWith('/t/BAD-7');
		stop();
		say({ type: 'bee.open', path: '/t/BAD-8' });
		expect(goto).toHaveBeenCalledOnce();
	});
});
