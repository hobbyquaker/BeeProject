import { expect, test, type Page } from '@playwright/test';
import { phone, signIn, watchForErrors } from './helpers';

// The illustrated guide: in the binary, in the language of the interface, reachable for everybody.

/** Every picture of the page is there and really a picture. */
async function picturesLoad(page: Page) {
	const pictures = page.locator('main .md img');
	await expect(pictures.first()).toBeVisible();
	for (const picture of await pictures.all()) {
		await picture.scrollIntoViewIfNeeded();
		await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(300);
	}
}

test('the guide from the account menu, page by page and back', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	await signIn(context, baseURL!);
	await page.goto('/');
	await page.getByRole('button', { name: 'Account' }).click();
	await page.getByRole('menuitem', { name: 'Help' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'What is this good for?' })).toBeVisible();
	await picturesLoad(page);
	await page.getByRole('link', { name: 'The board' }).click();
	await expect(page).toHaveURL(/\/help\/board$/);
	await expect(page.getByRole('heading', { level: 1, name: 'The board' })).toBeVisible();
	await picturesLoad(page);
	// Back to the start of the guide, and from there to where one was before it.
	await page.getByRole('link', { name: 'Back' }).click();
	await expect(page).toHaveURL(/\/help$/);
	await page.getByRole('link', { name: 'Back' }).click();
	await expect(page).toHaveURL(`${baseURL}/`);
	expect(errors).toEqual([]);
});

test('the guide on the phone, in German, with the stories side by side', async ({ browser, baseURL }) => {
	const mobile = await phone(browser, baseURL!);
	const project = await mobile.api.project('Guide');
	const page = mobile.page;
	await page.goto(`/m/${project.key}/more`);
	await page.getByRole('link', { name: 'Help' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'What is this good for?' })).toBeVisible();
	await page.evaluate(() => localStorage.setItem('bee.locale', 'de'));
	await page.goto('/help/phone');
	await expect(page.getByRole('heading', { level: 1, name: 'Auf dem Handy' })).toBeVisible();
	await picturesLoad(page);
	const tops = await page.locator('main .md img').evaluateAll((all) => all.map((i) => Math.round(i.getBoundingClientRect().top)));
	expect(new Set(tops).size).toBe(1);
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await mobile.context.close();
});

test('the guide without being signed in, and a page it does not have', async ({ page }) => {
	await page.goto('/help/nothing-here');
	await expect(page.getByRole('alert')).toContainText('no such page');
	await page.getByRole('link', { name: 'To the start of the guide' }).click();
	await expect(page.getByRole('heading', { level: 1, name: 'What is this good for?' })).toBeVisible();
});
