import { expect, test, type Page } from '@playwright/test';
import { newUser, phone, signIn, watchForErrors } from './helpers';

// Three places for settings: one's own, a project's, and the administration.

const nav = (page: Page) => page.getByRole('main').getByRole('navigation', { name: 'Sections' });
const scope = (page: Page) => page.getByTestId('settings-scope');

test('the account menu names all three places, the administration only for admins', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const project = await api.project('Three places', [nora.id]);
	const places = async (p: Page) => {
		await p.getByRole('button', { name: 'Account' }).click();
		return p.getByRole('menuitem', { name: /settings$|^Administration$/ });
	};

	await page.goto(`/p/${project.key}/board`);
	await expect(await places(page)).toHaveText(['Your settings', 'Project settings', 'Administration']);
	await page.getByRole('menuitem', { name: 'Project settings' }).click();
	await expect(page).toHaveURL(new RegExp(`/p/${project.key}/settings$`));
	await expect(scope(page)).toHaveText(`For everybody in “${project.name}”.`);

	await (await places(page)).filter({ hasText: 'Administration' }).click();
	await expect(page).toHaveURL(/\/admin$/);
	await expect(scope(page)).toContainText('For everybody who uses this BeeProject.');
	await nav(page).getByRole('link', { name: 'E-mail' }).click();
	await expect(page.getByText('Not set up')).toBeVisible();
	await nav(page).getByRole('link', { name: 'This installation' }).click();
	await expect(page.getByText(baseURL!, { exact: true })).toBeVisible();
	await expect(page.getByText('olga@example.org')).toBeVisible();

	await expect(page.getByRole('banner')).not.toContainText(project.name);

	// Without an open project there is none to name.
	await page.goto('/admin');
	await expect(await places(page)).toHaveText(['Your settings', 'Administration']);
	await page.keyboard.press('Escape');

	await nora.page.goto(`/p/${project.key}/board`);
	await expect(await places(nora.page)).toHaveText(['Your settings', 'Project settings']);
	await nora.page.goto('/admin#instance');
	await expect(nora.page.getByRole('heading', { name: 'This is for admins' })).toBeVisible();
	expect((await nora.context.request.get('/api/v1/instance')).status()).toBe(403);

	expect(errors).toEqual([]);
	await nora.context.close();
});

test('old addresses lead to where things are now', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Old links');
	const here = nav(page).locator('[aria-current]');
	for (const [from, name] of [
		[`/p/${project.key}/settings?section=labels`, 'Labels'],
		[`/p/${project.key}/settings`, 'General'],
		['/settings#notifications', 'Notifications'],
		['/settings#projects', 'Notifications'],
		['/settings#sessions', 'Profile and sign-in'],
		['/settings#assistant-admin', 'Assistant']
	]) {
		await page.goto(from);
		await expect(here, from).toContainText(name);
	}
	await expect(page).toHaveURL(/\/admin#assistant$/);

	// A section begins at its top, and "back" leaves the settings.
	await page.goto('/');
	await expect(page.getByRole('main').getByRole('heading', { name: 'Bad renovieren' })).toBeVisible();
	await page.goto('/settings#notifications');
	await expect(page.getByRole('heading', { name: 'Watch whole projects' })).toBeAttached();
	await page.getByRole('heading', { name: 'Watch whole projects' }).scrollIntoViewIfNeeded();
	await nav(page).getByRole('link', { name: 'Appearance and language' }).click();
	await expect(page.getByRole('heading', { name: 'Appearance and language' })).toBeInViewport();
	await expect(nav(page).getByRole('link', { name: 'Appearance and language' })).toBeFocused();
	await page.goBack();
	await expect(page).toHaveURL(baseURL! + '/');
	await expect(page.getByRole('main').getByRole('heading', { name: 'Bad renovieren' })).toBeVisible();
	expect(errors).toEqual([]);
});

test('the colour of a project: chosen by an owner, seen by everybody at once', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const project = await api.project('Colourful', [nora.id]);
	const color = async () => (await api.get(`/projects/${project.id}`)).color;
	const tile = (p: Page) =>
		p.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: project.name }).locator('[data-project-color]');

	await nora.page.goto('/');
	await expect(tile(nora.page)).toBeVisible();
	await page.goto(`/p/${project.key}/settings`);
	const palette = page.getByRole('radiogroup', { name: 'Colour' });
	await expect(palette.getByRole('radio')).toHaveCount(10);
	await expect(palette.getByRole('radio', { checked: true })).toHaveCount(1); // it has one without a choice
	expect(await color()).toBeNull();
	// Which one follows from the id: start from a known one.
	await api.patch(`/projects/${project.id}`, { color: 'rose' });
	await expect(palette.getByRole('radio', { name: 'Rose' })).toBeChecked();

	await palette.getByRole('radio', { name: 'Lilac' }).click();
	await expect.poll(color).toBe('lilac');
	await expect(page.getByText('Saved', { exact: true })).toBeVisible();
	await expect(tile(page)).toHaveAttribute('data-project-color', 'lilac');
	await expect(tile(nora.page)).toHaveAttribute('data-project-color', 'lilac');

	// By keyboard: the arrow keys go through the palette.
	await page.keyboard.press('ArrowRight');
	await expect.poll(color).toBe('stone');
	await expect(palette.getByRole('radio', { name: 'Stone' })).toBeFocused();
	await expect(palette.getByRole('radio', { name: 'Stone' })).toBeChecked();

	// Who is not an owner sees it and cannot change it.
	await nora.page.goto(`/p/${project.key}/settings`);
	await expect(nora.page.getByRole('radio', { name: 'Stone' })).toBeChecked();
	await expect(nora.page.getByRole('radio', { name: 'Rose' })).toBeDisabled();

	// What is typed in the form stays while the colour is saved, and while one looks at another section.
	await page.getByRole('textbox', { name: 'Name', exact: true }).fill('A new name');
	await palette.getByRole('radio', { name: 'Sky' }).click();
	await expect.poll(color).toBe('sky');
	await nav(page).getByRole('link', { name: 'Labels' }).click();
	await nav(page).getByRole('link', { name: 'General' }).click();
	await expect(page.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue('A new name');
	await expect(page.getByText('You have unsaved changes')).toBeVisible();

	expect(errors).toEqual([]);
	await nora.context.close();
});

test('the same on a phone, with a select for the sections', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Pocket');
	await api.patch(`/projects/${project.id}`, { color: 'rose' });
	const sections = page.getByRole('combobox', { name: 'Sections' });
	const choose = async (name: string) => {
		await sections.tap();
		await page.getByRole('option', { name }).tap();
		await expect(sections).toContainText(name);
		expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	};
	await page.goto(`/m/${project.key}/more`);
	await page.getByRole('link', { name: /^Administration/ }).tap();
	await expect(page).toHaveURL(/\/admin$/);
	await choose('E-mail');
	await expect(page.getByText('Not set up')).toBeVisible();
	await choose('This installation');
	await page.getByRole('link', { name: 'Back' }).tap();

	await page.getByRole('link', { name: /^Project settings/ }).tap();
	await expect(nav(page)).toBeHidden();
	await page.getByRole('radio', { name: 'Peach' }).tap();
	await expect.poll(async () => (await api.get(`/projects/${project.id}`)).color).toBe('peach');
	await choose('Labels');
	await expect(page).toHaveURL(new RegExp(`/m/${project.key}/settings#labels$`));
	expect(errors).toEqual([]);
	await context.close();
});
