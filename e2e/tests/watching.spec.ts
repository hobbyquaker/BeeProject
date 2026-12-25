import { expect, test, type Page } from '@playwright/test';
import { newUser, panel, phone, secondUser, signIn, watchForErrors } from './helpers';

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

const bell = (page: import('@playwright/test').Page) => page.getByRole('banner').getByRole('button', { name: /^Notifications/ });

test('watch a task, hear about its changes, stop, and stay out of it', async ({ context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const errors = watchForErrors(nora.page);
	const project = await api.project('Watch', [nora.id]);
	const task = await api.task(project, 'Paint the stairs');
	const other = await api.task(project, 'Order the carpet');
	const page = nora.page;

	await test.step('one press watches, and says what it means', async () => {
		await page.goto(`/p/${project.key}/board?task=${task.ref}`);
		await panel(page).getByRole('button', { name: 'Watch', exact: true }).click();
		const info = page.getByRole('dialog', { name: 'Watch this task' });
		await expect(info).toContainText('You are watching this task.');
		await expect(info.getByRole('listitem')).toHaveCount(2); // Olga created it, so she watches too
		await expect.poll(async () => (await nora.api.get(`/tasks/${task.id}`)).watching).toBe(true);
		await page.keyboard.press('Escape');
		await panel(page).getByRole('button', { name: 'Close' }).click();
	});

	await test.step('changes arrive live, as one quiet row', async () => {
		await expect(bell(page)).not.toHaveAccessibleName(/\d/);
		await api.patch(`/tasks/${task.id}`, { status_id: project.status['In Progress'] });
		await api.patch(`/tasks/${task.id}`, { priority: 'high' });
		await api.patch(`/tasks/${other.id}`, { priority: 'high' }); // not watched
		await expect(bell(page)).toHaveAccessibleName(/2 unread/);
		await expect(page.getByRole('region', { name: 'Messages' }).getByRole('listitem')).toHaveCount(0);
		await bell(page).click();
		const list = page.getByRole('dialog', { name: 'Notifications' });
		await expect(list.getByRole('listitem')).toHaveCount(1);
		await expect(list.getByRole('listitem')).toContainText('Paint the stairs');
		await expect(list.getByRole('listitem')).toContainText('moved it from Ready to In Progress');
		await list.getByRole('link').click();
		await expect(bell(page)).not.toHaveAccessibleName(/\d/);
	});

	await test.step('stopping is remembered, also after a comment; an assignment starts it again', async () => {
		await panel(page).getByRole('button', { name: 'Watching', exact: true }).click();
		const info = page.getByRole('dialog', { name: 'Watch this task' });
		await info.getByRole('button', { name: 'Stop watching' }).click();
		await expect(info).toContainText('You are not watching this task.');
		await expect.poll(async () => (await nora.api.get(`/tasks/${task.id}`)).watching).toBe(false);
		await nora.api.post(`/tasks/${task.id}/comments`, { body: 'Which colour?' });
		await page.reload();
		await expect(panel(page).getByRole('article').first()).toContainText('Which colour?');
		await expect(panel(page).getByRole('button', { name: 'Watch', exact: true })).toBeVisible();
		await api.patch(`/tasks/${task.id}`, { assignee_id: nora.id });
		await panel(page).getByRole('button', { name: 'Watching', exact: true }).click();
		await expect(info).toContainText('because it was given to you');
		await page.keyboard.press('Escape');
		await panel(page).getByRole('button', { name: 'Close' }).click();
	});

	await test.step('the whole project', async () => {
		await page.getByRole('banner').getByRole('button', { name: 'Watch project' }).click();
		await page.getByRole('switch', { name: 'Watch the whole project' }).click();
		await expect.poll(async () => (await nora.api.get(`/projects/${project.id}`)).watching).toBe(true);
		await page.keyboard.press('Escape');
		await page.goto(`/p/${project.key}/board?task=${other.ref}`);
		await panel(page).getByRole('button', { name: 'Watching', exact: true }).click();
		await expect(page.getByRole('dialog', { name: 'Watch this task' })).toContainText('because you watch the whole project');
	});

	expect(errors).toEqual([]);
	await nora.context.close();
});

const section = (page: Page, name: string) =>
	page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name }).click();

test('personal settings are saved and are there on another device', async ({ browser, baseURL }) => {
	const kim = await newUser(browser, baseURL!, 'Kim');
	const { page } = kim;
	const errors = watchForErrors(page);
	const project = await kim.api.project('Mine');
	const mine = async () => (await kim.api.get('/me/settings')) as Json;

	await test.step('what the server does not know it learns from the browser', async () => {
		await page.goto('/');
		await expect.poll(async () => { const s = await mine(); return [s.locale, s.timezone]; }).toEqual(['en', 'Europe/Berlin']);
	});

	await test.step('from the account menu to the page; the time zone is searched', async () => {
		await page.getByRole('button', { name: 'Account' }).click();
		await page.getByRole('menuitem', { name: 'Your settings' }).click();
		await expect(page).toHaveURL(/\/settings$/);
		await section(page, 'Appearance and language');
		const zone = page.getByRole('combobox', { name: 'Time zone' });
		await expect(zone).toHaveValue('Berlin');
		await zone.click();
		await zone.fill('lisb');
		await page.getByRole('option', { name: /Lisbon/ }).click();
		await expect.poll(async () => (await mine()).timezone).toBe('Europe/Lisbon');
		await expect(zone).toHaveValue('Lisbon');
	});

	await test.step('a project of the list is watched', async () => {
		await section(page, 'Notifications');
		await page.getByRole('switch', { name: project.name }).click();
		await expect.poll(async () => (await kim.api.get(`/projects/${project.id}`)).watching).toBe(true);
	});

	await test.step('the language goes along to the server', async () => {
		await section(page, 'Appearance and language');
		await page.getByRole('radio', { name: 'Deutsch' }).click();
		await expect(page.getByRole('heading', { name: 'Meine Einstellungen' })).toBeVisible();
		await expect.poll(async () => (await mine()).locale).toBe('de');
	});

	await test.step('a phone that never chose a language follows, and has the page in its own frame', async () => {
		await kim.api.patch('/me/settings', { digest: 'weekly', digest_weekday: 5, digest_time: '18:30', email_delay_minutes: 60 });
		const mobile = await phone(browser, baseURL!, { name: kim.name, email: kim.email });
		await mobile.page.goto(`/m/${project.key}/more`);
		await mobile.page.getByRole('link', { name: /Meine Einstellungen/ }).click();
		await expect(mobile.page).toHaveURL(/\/settings$/);
		const choose = async (name: string) => {
			await mobile.page.getByRole('combobox', { name: 'Bereiche' }).tap();
			await mobile.page.getByRole('option', { name }).tap();
		};
		await choose('Darstellung und Sprache');
		await expect(mobile.page.getByRole('combobox', { name: 'Zeitzone' })).toHaveValue('Lissabon');
		await choose('Benachrichtigungen');
		await expect(mobile.page.getByRole('radio', { name: 'Wöchentlich' })).toBeChecked();
		await expect(mobile.page.getByRole('combobox', { name: 'Tag' })).toContainText('Freitag');
		await expect(mobile.page.getByRole('switch', { name: project.name })).toBeChecked();
		expect(await mobile.page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
		await mobile.page.getByRole('link', { name: 'Zurück' }).click();
		await expect(mobile.page).toHaveURL(new RegExp(`/m/${project.key}/more$`));
		await mobile.context.close();
	});

	await test.step('this server has no mail: visible, not changeable, and it says why', async () => {
		await page.goto('/settings#notifications');
		await expect(page.getByText('Dieser Server kann noch keine E-Mails verschicken.')).toBeVisible();
		await expect(page.getByRole('switch', { name: 'E-Mails an mich schicken' })).toBeDisabled();
		await expect(page.getByRole('button', { name: 'Testmail senden' })).toBeDisabled();
	});

	await test.step('with mail: every change is saved right away', async () => {
		// The end-to-end server has no SMTP; only this one field of the answers is changed here.
		await page.route('**/api/v1/me/settings', async (route) => {
			const answer = await route.fetch();
			await route.fulfill({ response: answer, json: { ...(await answer.json()), mail_available: true } });
		});
		await page.reload();
		await page.getByRole('switch', { name: 'mich jemand erwähnt' }).click();
		await expect(page.getByText('Gespeichert', { exact: true })).toBeVisible();
		await expect.poll(async () => (await mine()).email_kinds).toMatchObject({ mentioned: false, assigned: true });
		await page.getByRole('radio', { name: 'Täglich' }).click();
		await expect(page.getByText(/^Jeden Tag um 18:30 Uhr, das nächste Mal (heute|morgen)\.$/)).toBeVisible();
		await expect.poll(async () => (await mine()).digest).toBe('daily');
	});

	expect(errors).toEqual([]);
	await kim.context.close();
});

test('unwatching in one browser shows in the other', async ({ browser, baseURL }) => {
	const kim = await newUser(browser, baseURL!, 'Kim');
	const project = await kim.api.project('Twice');
	const task = await kim.api.task(project, 'Sort the screws');
	const second = await secondUser(browser, baseURL!, { name: kim.name, email: kim.email });
	for (const p of [kim.page, second.page]) {
		await p.goto(`/p/${project.key}/board?task=${task.ref}`);
		await expect(panel(p).getByRole('button', { name: 'Watching', exact: true })).toBeVisible();
	}
	await kim.page.keyboard.press('w');
	await kim.page.getByRole('button', { name: 'Stop watching' }).click();
	await expect(panel(second.page).getByRole('button', { name: 'Watch', exact: true })).toBeVisible();
	await second.context.close();
	await kim.context.close();
});

test('the link in the mails leads to the notifications, on the desktop, on a phone and through the sign-in', async ({ browser, baseURL }) => {
	const kim = await newUser(browser, baseURL!, 'Kim');
	const errors = watchForErrors(kim.page);
	const link = '/settings#notifications'; // mail.SettingsPath
	/** The section's heading is in the upper part of the window, below the page's own bar. */
	const atTheTop = async (page: Page) => {
		const heading = page.getByRole('heading', { name: 'Notifications', exact: true });
		await expect(page.getByRole('switch', { name: 'Send me e-mail' })).toBeAttached(); // loaded
		await expect
			.poll(async () => {
				const y = (await heading.boundingBox())?.y ?? -1;
				return y > 40 && y < 200;
			})
			.toBe(true);
		await expect(heading).toBeInViewport({ ratio: 1 });
	};

	await kim.page.goto(link);
	await atTheTop(kim.page);

	const mobile = await phone(browser, baseURL!, { name: kim.name, email: kim.email });
	await mobile.page.goto(link);
	await atTheTop(mobile.page);
	await mobile.context.close();

	/** Signed out, on the way to the link; the page is complete, so that nothing of it is still loading when it is left. */
	const throughTheSignIn = async () => {
		await kim.context.clearCookies();
		await kim.page.goto('/login');
		await expect(kim.page.getByLabel('E-mail')).toBeVisible();
		await kim.page.goto(link);
		await expect(kim.page).toHaveURL(/\/login\?return_to=/);
		await kim.page.getByLabel('E-mail').fill(kim.email);
		await kim.page.getByRole('button', { name: 'Sign in as this person' }).click();
		await expect(kim.page).toHaveURL(/\/settings#notifications$/);
	};
	await throughTheSignIn();
	await atTheTop(kim.page);

	// The page has its settings before the app has asked who is there, and loads them again after that (B-19).
	let again = 0;
	await kim.page.route('**/api/v1/me', async (route) => {
		if (kim.page.url().includes('/settings#')) await new Promise((r) => setTimeout(r, 700));
		await route.continue();
	});
	await kim.page.route('**/api/v1/me/settings', async (route) => {
		if (++again > 1) await new Promise((r) => setTimeout(r, 700));
		await route.continue();
	});
	await throughTheSignIn();
	await atTheTop(kim.page);
	await expect.poll(() => again).toBe(2);
	await kim.page.waitForTimeout(1000); // the second answer is there
	await atTheTop(kim.page);

	// Whoever scrolls on is not taken back.
	await kim.page.mouse.move(700, 500);
	await kim.page.mouse.wheel(0, 400);
	await expect(kim.page.getByRole('heading', { name: 'Notifications', exact: true })).not.toBeInViewport();

	expect(errors).toEqual([]);
	await kim.context.close();
});
