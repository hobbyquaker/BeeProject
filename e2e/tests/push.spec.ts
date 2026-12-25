import { createDecipheriv, createECDH, hkdfSync, randomBytes } from 'node:crypto';
import { createServer, type Server } from 'node:http';
import { expect, test, type BrowserContext, type Page } from '@playwright/test';
import { newUser, panel, phone, signIn, watchForErrors, type Project } from './helpers';

// Notifications on the phone (item 100): the real server sends to a push service that runs here and decrypts what
// it gets; the message then goes into the real service worker of the browser. What is made up is the
// part in between, which would need Google's, Mozilla's or Apple's servers: the subscription.
test.skip(({ browserName }) => browserName !== 'chromium', 'delivering a push to the worker needs the DevTools protocol');
test.describe.configure({ mode: 'serial' });
// The complete browser, without a window: the small one that Playwright takes otherwise has no notifications.
test.use({ channel: 'chromium' });

interface Message {
	web_push: number;
	notification: { title: string; body: string; navigate: string; tag: string };
}

/** A device at the push service: the browser's half of the keys, and what arrived. */
class Device {
	private ecdh = createECDH('prime256v1');
	private auth = randomBytes(16);
	readonly got: Message[] = [];
	status = 201;
	constructor(readonly endpoint: string) {
		this.ecdh.generateKeys();
	}
	get json() {
		return { endpoint: this.endpoint, keys: { p256dh: this.ecdh.getPublicKey('base64url'), auth: this.auth.toString('base64url') } };
	}
	/** RFC 8291, written a second time and independently of the server's Go. */
	receive(body: Buffer) {
		const salt = body.subarray(0, 16);
		const sender = body.subarray(21, 21 + body[20]);
		const secret = this.ecdh.computeSecret(sender);
		const info = Buffer.concat([Buffer.from('WebPush: info\0'), this.ecdh.getPublicKey(), sender]);
		const ikm = Buffer.from(hkdfSync('sha256', secret, this.auth, info, 32));
		const key = Buffer.from(hkdfSync('sha256', ikm, salt, 'Content-Encoding: aes128gcm\0', 16));
		const nonce = Buffer.from(hkdfSync('sha256', ikm, salt, 'Content-Encoding: nonce\0', 12));
		const open = createDecipheriv('aes-128-gcm', key, nonce);
		const sealed = body.subarray(21 + body[20]);
		open.setAuthTag(sealed.subarray(-16));
		const plain = Buffer.concat([open.update(sealed.subarray(0, -16)), open.final()]);
		expect(plain.at(-1)).toBe(2);
		this.got.push(JSON.parse(plain.subarray(0, -1).toString('utf8')) as Message);
	}
}

const devices = new Map<string, Device>();
let service: Server | undefined;
let origin = '';

test.beforeAll(async ({ baseURL }) => {
	const port = Number(new URL(baseURL!).port) + 1000; // BEE_DEV_PUSH_ORIGIN in start-server.sh
	origin = `http://127.0.0.1:${port}`;
	const server = createServer((req, res) => {
		const chunks: Buffer[] = [];
		req.on('data', (c: Buffer) => chunks.push(c));
		req.on('end', () => {
			const device = devices.get(origin + req.url);
			if (device && device.status < 300) device.receive(Buffer.concat(chunks));
			res.writeHead(device?.status ?? 404).end();
		});
	});
	await new Promise<void>((done) => server.listen(port, '127.0.0.1', done));
	service = server;
});
test.afterAll(() => void service?.close()); // none where the tests are skipped

/** Gives the browser a push service: from now on it can subscribe, once somebody asks. */
async function withPushService(context: BrowserContext): Promise<Device> {
	const device = new Device(`${origin}/push/${randomBytes(6).toString('hex')}`);
	devices.set(device.endpoint, device);
	await context.grantPermissions(['notifications']);
	await context.addInitScript((json) => {
		const KEY = 'test.subscribed';
		const subscription = {
			endpoint: json.endpoint,
			options: {},
			toJSON: () => json,
			unsubscribe: async () => {
				localStorage.removeItem(KEY);
				return true;
			}
		};
		PushManager.prototype.getSubscription = async () => (localStorage.getItem(KEY) ? (subscription as unknown as PushSubscription) : null);
		PushManager.prototype.subscribe = async (options) => {
			const key = options?.applicationServerKey as Uint8Array;
			if (!options?.userVisibleOnly || key.length !== 65 || !navigator.userActivation.isActive) throw new Error('not like this');
			localStorage.setItem(KEY, '1');
			return subscription as unknown as PushSubscription;
		};
	}, device.json);
	return device;
}

/** Hands a message to the page's service worker, as the browser does when one arrives. */
async function deliver(page: Page, message: Message) {
	const cdp = await page.context().newCDPSession(page);
	const registration = new Promise<string>((found) =>
		cdp.on('ServiceWorker.workerRegistrationUpdated', ({ registrations }) => {
			const mine = registrations.find((r) => page.url().startsWith(r.scopeURL) && !r.isDeleted);
			if (mine) found(mine.registrationId);
		})
	);
	await cdp.send('ServiceWorker.enable');
	await cdp.send('ServiceWorker.deliverPushMessage', { origin: new URL(page.url()).origin, registrationId: await registration, data: JSON.stringify(message) });
	await cdp.detach();
}

const shown = (page: Page) =>
	page.evaluate(async () => (await (await navigator.serviceWorker.ready).getNotifications()).map((n) => `${n.title} | ${n.body}`));

/** Taps the one notification that is shown. There is no screen to tap on: the worker gets the event. */
async function tap(page: Page) {
	const worker = page.context().serviceWorkers()[0];
	await worker.evaluate(async () => {
		const scope = self as unknown as ServiceWorkerGlobalScope;
		const [notification] = await scope.registration.getNotifications();
		const event = new NotificationEvent('notificationclick', { notification });
		let done: Promise<unknown> = Promise.resolve();
		// A made-up event may not be extended.
		Object.defineProperty(event, 'waitUntil', { value: (p: Promise<unknown>) => (done = p) });
		scope.dispatchEvent(event);
		await done;
	});
}

const onSwitch = (page: Page) => page.getByRole('switch', { name: /^Notify me on this device/ });

async function switchOn(page: Page) {
	await page.goto('/settings#notifications');
	await expect(onSwitch(page)).toBeEnabled();
	await expect(onSwitch(page)).not.toBeChecked();
	await onSwitch(page).click();
	await expect(onSwitch(page)).toBeChecked();
}

test('switched on, told of an assignment, tapped, and off again', async ({ browser, context, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const errors = watchForErrors(nora.page);
	const project: Project = await api.project('Push', [nora.id]);
	const { page } = nora;
	const device = await withPushService(nora.context);
	// Tests that go before may have left the settings in German; the messages follow them.
	await nora.api.patch('/me/settings', { locale: 'en', timezone: 'Europe/Berlin' });

	await test.step('one tap in the settings, and a test', async () => {
		await switchOn(page);
		await expect(page.getByRole('group', { name: 'Notify me when' }).getByRole('switch')).toHaveCount(5);
		await page.getByRole('button', { name: 'Send a test', exact: true }).click();
		await expect(page.getByText('Sent. It should show up any moment.')).toBeVisible();
		expect(device.got.shift()?.notification.title).toBe('It works');
	});

	const task = await api.task(project, 'Repair the gate', { assignee_id: nora.id });
	await test.step('the worker shows what the server sent', async () => {
		await expect.poll(() => device.got.length, { timeout: 10_000 }).toBe(1);
		const message = device.got.shift()!;
		expect(message.web_push).toBe(8030);
		expect(message.notification.navigate).toBe(`${baseURL}/t/${task.ref}`);
		await deliver(page, message);
		await expect.poll(() => shown(page)).toEqual(['Repair the gate | Olga Meier assigned the task to you']);
	});

	await test.step('a tap opens the task in the window that is there, and it is read', async () => {
		await page.evaluate(() => ((window as unknown as { same: boolean }).same = true));
		await tap(page);
		await expect(page).toHaveURL(new RegExp(`/t/${task.ref}$`));
		await expect(page.getByRole('heading', { name: 'Repair the gate' }).first()).toBeVisible();
		expect(await page.evaluate(() => (window as unknown as { same?: boolean }).same)).toBe(true);
		expect(await shown(page)).toEqual([]);
	});

	await test.step('off', async () => {
		await page.goto('/settings#notifications');
		await expect(onSwitch(page)).toBeChecked();
		await onSwitch(page).click();
		await expect(onSwitch(page)).not.toBeChecked();
		expect((await nora.api.get('/me/push')).devices).toEqual([]);
	});
	expect(errors).toEqual([]);
	await nora.context.close();
});

test('on a phone the tap opens the task there; signing out ends it', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!, { name: 'Lea Brandt', email: 'lea.push@example.org' });
	const project = await api.project('Pocket');
	const task = await api.task(project, 'Oil the hinges');
	// The phone of the helpers says that it is an iPhone, where only the app on the home screen can.
	await page.goto('/settings#notifications');
	await expect(page.getByText(/On an iPhone or iPad this works in the app only/)).toBeVisible();
	await expect(onSwitch(page)).toHaveCount(0);

	await context.addInitScript(() => Object.defineProperty(navigator, 'standalone', { value: true }));
	await withPushService(context);
	await page.reload();
	await expect(onSwitch(page)).toBeEnabled();
	await onSwitch(page).click();
	await expect(onSwitch(page)).toBeChecked();
	const list = (await api.get('/me/push')).devices as { name: string }[];
	expect(list.map((d) => d.name)).toEqual(['iPhone']);

	await deliver(page, { web_push: 8030, notification: { title: 'Oil the hinges', body: '', navigate: `${baseURL}/t/${task.ref}`, tag: 'n1' } });
	await expect.poll(() => shown(page)).toHaveLength(1);
	await tap(page);
	await expect(page).toHaveURL(new RegExp(`/m/${project.key}/todo\\?task=${task.ref}`));
	await expect(panel(page)).toContainText('Oil the hinges');

	await page.goto('/settings#sessions');
	await page.getByRole('main').getByRole('button', { name: 'Sign out', exact: true }).click();
	await expect(page).toHaveURL(/\/login/);
	await expect.poll(() => page.evaluate(() => localStorage.getItem('test.subscribed'))).toBeNull();
	const again = await signIn(context, baseURL!, { name: 'Lea Brandt', email: 'lea.push@example.org' });
	expect((await again.get('/me/push')).devices).toEqual([]);
	await context.close();
});

test('a device that is gone is not kept', async ({ browser, baseURL }) => {
	const nora = await newUser(browser, baseURL!, 'Nora');
	const device = await withPushService(nora.context);
	await switchOn(nora.page);
	device.status = 410;
	await nora.page.getByRole('button', { name: 'Send a test', exact: true }).click();
	await expect(nora.page.getByText(/had been switched off meanwhile/)).toBeVisible();
	await expect(onSwitch(nora.page)).not.toBeChecked();
	expect((await nora.api.get('/me/push')).devices).toEqual([]);
	await nora.context.close();
});
