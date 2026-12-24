import { expect, test, type Page } from '@playwright/test';
import { addSection, newUser, panel, secondUser, signIn, uniqueKey, watchForErrors } from './helpers';

// A session that ends while somebody works: the login page, then back to the same place with what
// was typed. The sessions end through "sign out everywhere", so the tests use people of their own.

async function signInAgain(page: Page, who: { name: string; email: string }) {
	await expect(page).toHaveURL(/\/login\?return_to=/);
	await page.getByLabel('E-mail').fill(who.email);
	await page.getByRole('button', { name: 'Sign in as this person' }).click();
}

test('sign out everywhere, and unsaved text survives signing in again', async ({ browser, baseURL }) => {
	const lea = await newUser(browser, baseURL!, 'Lea');
	const errors = watchForErrors(lea.page);
	const project = await lea.api.project('Sessions');
	const task = await lea.api.task(project, 'Order the curtains');
	const word = uniqueKey().toLowerCase();
	await lea.api.post('/wiki/pages', { parent_path: '', title: `Curtains ${word}`, body: 'Measure twice.' });
	const phone = await secondUser(browser, baseURL!, lea);
	const page = lea.page;

	await test.step('a comment being written', async () => {
		await page.goto(`/p/${project.key}/board?task=${task.ref}`);
		await panel(page).getByRole('button', { name: 'Write a comment…' }).click();
		await panel(page).getByRole('textbox', { name: 'Comment' }).click();
		await page.keyboard.type('The blue ones are sold out.');
		await phone.api.post('/auth/logout-all');
		await panel(page).getByRole('button', { name: 'Send' }).click();
		await signInAgain(page, lea);
		await expect(page).toHaveURL(new RegExp(`/p/${project.key}/board\\?task=${task.ref}$`));
		await expect(panel(page).getByRole('textbox', { name: 'Comment' })).toContainText('The blue ones are sold out.');
	});

	await test.step('a wiki page being written, saved right after the last key', async () => {
		await page.goto(`/wiki/curtains-${word}?edit`);
		const main = page.getByRole('main');
		const body = main.getByRole('textbox', { name: 'Text of the page' });
		await body.click();
		await page.keyboard.press('Control+End');
		await page.keyboard.type(' Then cut.');
		const again = await secondUser(browser, baseURL!, lea);
		await page.keyboard.type(' Once.');
		await again.api.post('/auth/logout-all');
		// Somebody else's change of the wiki (the other tests) can make the page ask the server first
		// and find out by that: then there is no button any more, and the text is kept all the same.
		await Promise.race([
			main.getByRole('button', { name: 'Save', exact: true }).click().catch(() => {}),
			page.waitForURL(/\/login/)
		]);
		await again.context.close();
		await signInAgain(page, lea);
		await expect(page).toHaveURL(new RegExp(`/wiki/curtains-${word}\\?edit$`));
		await expect(body).toContainText('Measure twice. Then cut. Once.');
	});

	await test.step('sign out everywhere from the account menu', async () => {
		const elsewhere = await secondUser(browser, baseURL!, lea);
		await elsewhere.page.goto(`/p/${project.key}/board`);
		await page.goto('/');
		await page.getByRole('button', { name: 'Account' }).click();
		await page.getByRole('menuitem', { name: 'Sign out everywhere' }).click();
		const dialog = page.getByRole('dialog', { name: 'Sign out everywhere?' });
		await expect(dialog).toContainText('on every device');
		await dialog.getByRole('button', { name: 'Sign out everywhere' }).click();
		await expect(page).toHaveURL(/\/login$/);
		// The other browser notices at its next request.
		await elsewhere.page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: 'Up next' }).click();
		await expect(elsewhere.page).toHaveURL(/\/login\?return_to=/);
		await elsewhere.context.close();
	});

	expect(errors).toEqual([]);
	await phone.context.close();
	await lea.context.close();
});

test('a half-written decision survives a reload and signing in again', async ({ browser, baseURL }) => {
	const lea = await newUser(browser, baseURL!, 'Lea');
	const finn = await newUser(browser, baseURL!, 'Finn');
	const errors = watchForErrors(lea.page);
	const project = await lea.api.project('Decisions', [finn.id]);
	const task = await lea.api.task(project, 'Order the curtains');
	const page = lea.page;
	const url = `/p/${project.key}/board?task=${task.ref}`;
	const decisions = panel(page).locator('[data-section="decisions"]');
	const field = (name: string) => decisions.getByRole('textbox', { name, exact: true });
	const endSessions = async () => {
		const elsewhere = await secondUser(browser, baseURL!, lea);
		await elsewhere.api.post('/auth/logout-all');
		await elsewhere.context.close();
	};

	await test.step('a new decision, the first one of the task', async () => {
		const complete = async () => {
			await expect(field('What is there to decide?')).toHaveValue('Which colour?');
			await expect(field('Option 1')).toHaveValue('Blue');
			await expect(field('Option 2')).toHaveValue('Green');
			await expect(field('Price of option 2')).toHaveValue('120');
		};
		await page.goto(url);
		await addSection(page, 'Decision');
		await field('What is there to decide?').fill('Which colour?');
		await field('Option 1').fill('Blue');
		await field('Option 2').fill('Green');
		await field('Price of option 2').fill('120');
		await page.reload();
		await complete();
		await endSessions();
		await decisions.getByRole('button', { name: 'Save decision' }).click();
		await signInAgain(page, lea);
		await complete();
	});

	await test.step('somebody else in the same browser does not see it', async () => {
		await signIn(lea.context, baseURL!, finn);
		await page.goto(url);
		await expect(panel(page).getByRole('group', { name: 'Add to this task' })).toBeVisible();
		await expect(decisions).toHaveCount(0);
		await signIn(lea.context, baseURL!, lea);
		await page.goto(url);
		await decisions.getByRole('button', { name: 'Save decision' }).click();
		await expect(decisions.getByRole('heading', { name: 'Which colour?' })).toBeVisible();
	});

	await test.step('an option being added, one being edited', async () => {
		await decisions.getByRole('button', { name: 'Add an option' }).click();
		await field('Option').fill('Red');
		await field('Price').fill('95');
		await page.reload();
		await expect(field('Option')).toHaveValue('Red');
		await expect(field('Price')).toHaveValue('95');
		await decisions.getByRole('button', { name: 'Add', exact: true }).click();
		await expect(decisions.getByRole('radio')).toHaveCount(3);
		await decisions.getByRole('button', { name: 'Close', exact: true }).click();

		await decisions.getByRole('button', { name: 'Actions for “Blue”' }).click();
		await page.getByRole('menuitem', { name: 'Edit option' }).click();
		await field('Option').fill('Dark blue');
		await endSessions();
		await decisions.getByRole('button', { name: 'Save', exact: true }).click();
		await signInAgain(page, lea);
		await expect(field('Option')).toHaveValue('Dark blue');
		await decisions.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(decisions.getByRole('radio', { name: /Dark blue/ })).toHaveCount(1);
	});

	await test.step('nothing comes back after saving or cancelling', async () => {
		await decisions.getByRole('button', { name: 'Add an option' }).click();
		await field('Option').fill('Yellow');
		await decisions.getByRole('button', { name: 'Close', exact: true }).click();
		await page.reload();
		await expect(decisions.getByRole('radio')).toHaveCount(3);
		await expect(field('Option')).toHaveCount(0);
		await expect(field('What is there to decide?')).toHaveCount(0);
		const left = await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('bee.draft.')));
		expect(left).toEqual([]);
	});

	expect(errors).toEqual([]);
	await finn.context.close();
	await lea.context.close();
});

test('a link to a heading of the wiki leads there, also through the sign-in and past what loads late', async ({ browser, baseURL }) => {
	const lea = await newUser(browser, baseURL!, 'Lea');
	const errors = watchForErrors(lea.page);
	const word = uniqueKey().toLowerCase();
	const part = (n: number) => `## Part ${n}\n\n${'Measure twice, cut once.\n\n'.repeat(15)}`;
	const body = [1, 2, 3, 4, 5, 6].map(part).join('');
	const made = await lea.api.post('/wiki/pages', { parent_path: '', title: `Manual ${word}`, body });
	const link = `/wiki/${made.path}#part-4`;
	const page = lea.page;
	const heading = page.getByRole('main').getByRole('heading', { name: 'Part 4' });
	const top = async () => Math.round((await heading.boundingBox())?.y ?? -1);
	const atTheTop = () => expect.poll(async () => (await top()) > 40 && (await top()) < 200).toBe(true);

	await page.goto(link);
	await atTheTop();

	// Something above grows long after the page is there, as a picture does.
	await page.getByRole('main').getByRole('heading', { name: 'Part 1' }).evaluate((el) => (el.style.paddingTop = '600px'));
	await page.waitForTimeout(300);
	await atTheTop();

	await lea.context.clearCookies();
	await page.goto('/login');
	await expect(page.getByLabel('E-mail')).toBeVisible();
	await page.goto(link);
	await signInAgain(page, lea);
	await expect(page).toHaveURL(new RegExp(`${link}$`));
	await atTheTop();

	expect(errors).toEqual([]);
	await lea.context.close();
});

test('a link to the decisions of a task leads there, also when they load late', async ({ browser, baseURL }) => {
	const lea = await newUser(browser, baseURL!, 'Lea');
	const errors = watchForErrors(lea.page);
	const project = await lea.api.project('Decisions');
	const task = await lea.api.task(project, 'Choose the tiles', { description: 'Measure twice, cut once.\n\n'.repeat(30) });
	for (const n of [1, 2, 3, 4]) {
		const options = ['Blue', 'White', 'Green', 'Grey'].map((title) => ({ title, description: 'In stock.' }));
		await lea.api.post(`/tasks/${task.id}/decisions`, { question: `Which tiles for wall ${n}?`, options });
	}
	const page = lea.page;
	await page.route('**/decisions*', async (route) => {
		await new Promise((r) => setTimeout(r, 1200)); // before that there is too little below to scroll to
		await route.continue();
	});
	await page.goto(`/p/${project.key}/board?task=${task.ref}#decisions`);
	const section = panel(page).locator('[data-section="decisions"]');
	await expect(section).toContainText('Which tiles for wall 4?');
	await expect.poll(async () => { const y = (await section.boundingBox())?.y ?? -1; return y >= 0 && y < 150; }).toBe(true);

	expect(errors).toEqual([]);
	await lea.context.close();
});
