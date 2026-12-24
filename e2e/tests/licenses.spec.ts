import { expect, test } from '@playwright/test';
import { phone, signIn, watchForErrors } from './helpers';

// What the dependencies ask to be passed on: always reachable, loaded only when somebody looks.

test('the licences from the account menu', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const asked: string[] = [];
	page.on('request', (r) => asked.push(new URL(r.url()).pathname));
	await signIn(context, baseURL!);
	await page.goto('/');
	await page.getByRole('button', { name: 'Account' }).click();
	const entry = page.getByRole('menuitem', { name: 'Licences' });
	await expect(entry).toBeVisible();
	expect(asked).not.toContain('/licenses.txt');
	await entry.click();
	await expect(page).toHaveURL(/\/licenses$/);
	const main = page.getByRole('main');
	await expect(main.getByText('BeeProject (this program)')).toBeVisible();
	await main.getByText(/^tailwindcss \d/).click();
	await expect(main.getByText('Copyright (c) Tailwind Labs, Inc.')).toBeVisible();
	await main.getByRole('link', { name: 'Back' }).click();
	await expect(page).toHaveURL(`${baseURL}/`);
	expect(errors).toEqual([]);
});

test('the licences on the phone, and without being signed in', async ({ browser, baseURL, request }) => {
	const mobile = await phone(browser, baseURL!);
	const project = await mobile.api.project('Licences');
	const page = mobile.page;
	await page.goto(`/m/${project.key}/more`);
	await page.getByRole('link', { name: 'Licences' }).click();
	await expect(page.getByText('BeeProject (this program)')).toBeVisible();
	// Long names and texts stay inside the screen.
	await page.getByText(/^Go standard library/).click();
	expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
	await page.getByRole('link', { name: 'Back' }).click();
	await expect(page).toHaveURL(new RegExp(`/m/${project.key}/more$`));
	await mobile.context.close();

	const text = await request.get('/licenses.txt');
	expect(text.headers()['content-type']).toBe('text/plain; charset=utf-8');
	expect(await text.text()).toContain('GNU AFFERO GENERAL PUBLIC LICENSE');
});
