import { expect, test } from '@playwright/test';
import { png, secondUser, signIn, uniqueKey, watchForErrors } from './helpers';

// The wiki through its interface. The wiki is one for the whole instance, so every test writes
// pages of its own (a unique word in the title) and leaves the pages of the demo data alone.

test('a wiki page: create, edit with a picture, history and restore, move, print', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const word = uniqueKey().toLowerCase();
	const main = page.getByRole('main');
	const title = main.getByRole('textbox', { name: 'Title of the page' });
	const body = main.getByRole('textbox', { name: 'Text of the page' });
	const slug = `boiler-${word}`;

	await test.step('create', async () => {
		await page.goto('/wiki');
		await main.getByRole('link', { name: 'New page' }).first().click();
		await expect(page).toHaveURL(/\/wiki\?new/);
		await title.fill(`Boiler ${word}`);
		await body.click();
		await page.keyboard.type('Serviced every spring.');
		await main.locator('button[type="submit"]').or(main.getByRole('button', { name: 'Create page' })).first().click();
		await expect(page).toHaveURL(new RegExp(`/wiki/${slug}$`));
		await expect(main.getByRole('article').getByRole('heading', { level: 1 })).toHaveText(`Boiler ${word}`);
		// It is in the tree.
		await expect(main.getByRole('navigation', { name: 'Pages' }).locator(`a[href="/wiki/${slug}"]`)).toBeVisible();
	});

	await test.step('edit in the simple mode, with a picture', async () => {
		await main.getByRole('article').locator(`a[href$="?edit"]`).click();
		await expect(page).toHaveURL(/\?edit/);
		await body.click();
		await page.keyboard.press('Control+End');
		await page.keyboard.press('Enter');
		await page.keyboard.type('The filter is behind the front panel.');
		const chooser = page.waitForEvent('filechooser');
		await main.getByRole('button', { name: 'Add pictures' }).click();
		await (await chooser).setFiles({ name: 'boiler.png', mimeType: 'image/png', buffer: png });
		await expect(body.getByRole('img', { name: /^boiler/ })).toBeVisible();
		await main.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page).toHaveURL(new RegExp(`/wiki/${slug}$`));
		const img = main.getByRole('article').getByRole('img', { name: /^boiler/ });
		// Served from the wiki's media and decoded, under the Content-Security-Policy.
		await expect.poll(() => img.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBe(2);
		const saved = await api.get(`/wiki/pages/${slug}`);
		expect(saved.body).toContain('Serviced every spring.\n\nThe filter is behind the front panel.');
		expect(saved.body).toMatch(/!\[boiler[^\]]*\]\(\/api\/v1\/wiki\/media\/[^)]+\)/);
	});

	await test.step('history with the changes, and restore', async () => {
		await page.goto(`/wiki/${slug}?history`);
		const versions = main.getByRole('listitem').filter({ has: page.locator('a[href*="rev="]') });
		await expect(versions).toHaveCount(2);
		// The newest version shows what was added.
		await expect(main.getByRole('region').last()).toContainText('The filter is behind the front panel.');
		await versions.last().getByRole('link').click();
		await expect(page).toHaveURL(/rev=/);
		await main.getByRole('button', { name: 'Restore this version' }).click();
		await page.getByRole('alertdialog').or(page.getByRole('dialog')).last().getByRole('button', { name: 'Restore' }).click();
		await expect.poll(async () => (await api.get(`/wiki/pages/${slug}`)).body.trim()).toBe('Serviced every spring.');
		// Restoring is a new version, nothing is lost.
		expect((await api.get(`/wiki/pages/${slug}/history`) as unknown as unknown[]).length).toBe(3);
	});

	await test.step('move under another page', async () => {
		const parent = await api.post('/wiki/pages', { parent_path: '', title: `Cellar ${word}`, body: 'Down the stairs.' });
		await page.goto(`/wiki/${slug}`);
		await main.getByRole('article').getByRole('button', { name: 'More' }).click();
		await page.getByRole('menuitem', { name: 'Move…' }).click();
		const dialog = page.getByRole('dialog');
		await dialog.getByRole('combobox').first().fill(`Cellar ${word}`);
		await dialog.getByRole('option', { name: `Cellar ${word}` }).click();
		await dialog.getByRole('contentinfo').getByRole('button').last().click();
		await expect(page).toHaveURL(new RegExp(`/wiki/${parent.path}/${slug}$`));
		const tree = (await api.get('/wiki/tree')) as unknown as { path: string; children?: { path: string }[] }[];
		expect(JSON.stringify(tree)).toContain(`${parent.path}/${slug}`);
		// The old address still finds the page.
		await page.goto(`/wiki/${slug}`);
		await expect(main.getByRole('heading', { level: 1 })).toBeVisible();
	});

	await test.step('the print view', async () => {
		const parentPath = `cellar-${word}`;
		await page.goto(`/wiki/_print?path=${parentPath}&subtree=1`);
		// The page and the one below it, without the application around them.
		await expect(page.getByRole('heading', { name: `Cellar ${word}` }).last()).toBeVisible();
		await expect(page.getByRole('heading', { name: `Boiler ${word}` }).last()).toBeVisible();
		await expect(page.getByText('Serviced every spring.')).toBeVisible();
		await expect(page.getByRole('button', { name: /Print/ })).toBeVisible();
		await page.emulateMedia({ media: 'print' });
		await expect(page.getByRole('button', { name: /Print/ })).toBeHidden();
		await expect(page.getByText('Serviced every spring.')).toBeVisible();
		await page.emulateMedia({ media: 'screen' });
	});
	expect(errors).toEqual([]);
});

test('two people change the same place of a wiki page', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const word = uniqueKey().toLowerCase();
	const created = await api.post('/wiki/pages', {
		parent_path: '',
		title: `Meters ${word}`,
		body: 'The water meter is in the cellar.\n\nThe gas meter is outside.'
	});
	const main = page.getByRole('main');
	const body = main.getByRole('textbox', { name: 'Text of the page' });

	// Olga opens the editor …
	await page.goto(`/wiki/${created.path}?edit`);
	await expect(body).toContainText('The water meter');

	// … and Jonas, in his browser, rewrites the first sentence and saves.
	const other = await secondUser(browser, baseURL!);
	const otherErrors = watchForErrors(other.page);
	await other.page.goto(`/wiki/${created.path}?edit`);
	const otherBody = other.page.getByRole('main').getByRole('textbox', { name: 'Text of the page' });
	await otherBody.getByText('The water meter is in the cellar.').click();
	await other.page.keyboard.press('End');
	await other.page.keyboard.type(' Behind the shelf.');
	await other.page.getByRole('main').getByRole('button', { name: 'Save', exact: true }).click();
	await expect(other.page).toHaveURL(new RegExp(`/wiki/${created.path}$`));

	// Olga is told that the page has changed under her.
	await expect(main.getByText(/Jonas Meier has just changed this page/)).toBeVisible();
	await body.getByText('The water meter is in the cellar.').click();
	await page.keyboard.press('End');
	await page.keyboard.type(' Left of the door.');
	await main.getByRole('button', { name: 'Save', exact: true }).click();

	// The same sentence, changed twice: she chooses, nothing is saved before that.
	await expect(main.getByRole('heading', { name: 'You both changed the same place' })).toBeVisible();
	expect((await api.get(`/wiki/pages/${created.path}`)).body).toContain('Behind the shelf.');
	await main.getByRole('button', { name: 'Take mine' }).first().click();
	await main.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page).toHaveURL(new RegExp(`/wiki/${created.path}$`));
	const saved = (await api.get(`/wiki/pages/${created.path}`)).body;
	expect(saved).toContain('The water meter is in the cellar. Left of the door.');
	expect(saved).not.toContain('Behind the shelf.');
	expect(saved).toContain('The gas meter is outside.');
	// Jonas's version stays in the history.
	expect((await api.get(`/wiki/pages/${created.path}/history`) as unknown as unknown[]).length).toBe(3);

	expect(errors).toEqual([]);
	expect(otherErrors).toEqual([]);
	await other.context.close();
});

test('the page tree is open, and keeps what was folded', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const word = uniqueKey().toLowerCase();
	const add = async (parent: string, title: string) =>
		(await api.post('/wiki/pages', { parent_path: parent, title: `${title} ${word}`, body: 'Text.' })).path as string;
	const shelf = await add('', 'Shelf');
	const book = await add(shelf, 'Book');
	const leaf = await add(book, 'Leaf');
	const tree = page.getByRole('main').getByRole('navigation', { name: 'Pages' });
	const row = (path: string) => tree.locator(`a[href="/wiki/${path}"]`);
	const fold = (title: string) => tree.getByRole('button', { name: `Hide subpages of ${title} ${word}` });
	const menu = async (item: string) => {
		await page.getByRole('button', { name: 'Page tree options' }).click();
		await page.getByRole('menuitem', { name: item }).click();
	};

	await test.step('everything is open, also for those who had the folded tree before', async () => {
		await page.goto('/licenses.txt');
		await page.evaluate((open) => localStorage.setItem('bee.wiki.open', JSON.stringify(open)), [shelf]);
		await page.goto('/wiki');
		await expect(row(leaf)).toBeVisible();
	});

	await test.step('a folded branch stays folded, a new page elsewhere is in sight', async () => {
		await fold('Book').click();
		await expect(row(leaf)).toBeHidden();
		const second = await add(shelf, 'Second');
		const below = await add(second, 'Below');
		await expect(row(below)).toBeVisible();
		await page.reload();
		await expect(row(below)).toBeVisible();
		await expect(row(leaf)).toBeHidden();
	});

	await test.step('the page being read is in sight, and its branch can still be folded', async () => {
		await page.goto(`/wiki/${leaf}`);
		await expect(row(leaf)).toBeInViewport();
		await fold('Book').click();
		await expect(row(leaf)).toBeHidden();
	});

	await test.step('collapse and expand all', async () => {
		await menu('Collapse all');
		// The way to the page being read stays open.
		await expect(row(leaf)).toBeInViewport();
		await expect(row(`${shelf}/second-${word}/below-${word}`)).toBeHidden();
		await page.goto('/wiki');
		await expect(row(shelf)).toBeVisible();
		await expect(row(book)).toBeHidden();
		await menu('Expand all');
		await expect(row(leaf)).toBeVisible();
		await page.reload();
		await expect(row(leaf)).toBeVisible();
	});
	expect(errors).toEqual([]);
});
