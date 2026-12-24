import { expect, test } from '@playwright/test';
import { phone, signIn, watchForErrors } from './helpers';

/** `YYYY-MM-DD` some days from today, in the browser's time zone. */
const inDays = (n: number) => new Intl.DateTimeFormat('sv-SE', { timeZone: 'Europe/Berlin' }).format(new Date(Date.now() + n * 86_400_000));
const german = (date: string) => date.split('-').reverse().join('.');

test('a date field speaks the language of the interface, not of the browser', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Dates');
	// The browser is English (playwright.config.ts), the interface German.
	await context.addInitScript(() => localStorage.setItem('bee.locale', 'de'));
	await page.goto(`/p/${project.key}/settings`);

	const field = page.getByRole('combobox', { name: 'Zieldatum' });
	await field.click();
	await field.pressSequentially('irgendwann');
	await field.press('Tab');
	await expect(field).toHaveValue('irgendwann');
	await expect(page.getByRole('alert')).toContainText('nicht eindeutig ein Datum');
	await expect(page.getByRole('button', { name: 'Speichern' })).toBeDisabled();

	await field.fill('24.12.2030');
	await field.press('Enter');
	await expect(page.getByText('Gespeichert').first()).toBeVisible();
	expect((await api.get(`/projects/${project.id}`)).target_date).toBe('2030-12-24');

	// With the keys through the month: one day on.
	await field.press('ArrowDown');
	await page.keyboard.press('ArrowRight');
	await page.keyboard.press('Enter');
	await expect(field).toHaveValue('25.12.2030');
	await expect(field).toBeFocused();
	expect(errors).toEqual([]);
});

test('from and to of a booking know each other, and Escape closes one thing at a time', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Range');
	const task = await api.task(project, 'Lay the pipes');
	await page.goto(`/p/${project.key}/contractors`);
	await page.getByRole('button', { name: 'Plan a booking' }).first().click();
	const dialog = page.getByRole('dialog', { name: 'Plan a booking' });
	await dialog.getByRole('combobox', { name: /task/i }).click();
	await page.getByRole('option', { name: /Lay the pipes/ }).click();

	const from = dialog.getByRole('combobox', { name: 'Date', exact: true });
	const to = dialog.getByRole('combobox', { name: 'Until', exact: true });
	await from.fill('+10');
	await from.press('Tab');
	await to.fill('+12');
	await to.press('Tab');
	await from.fill('+20');
	await from.press('Tab');
	await expect(to).not.toHaveValue('+12');

	await to.click();
	const month = page.getByRole('dialog', { name: 'Until' });
	await expect(month).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(month).toBeHidden();
	await expect(dialog).toBeVisible();

	await dialog.getByRole('button', { name: 'Plan it' }).click();
	await expect(dialog).toBeHidden();
	const [booking] = (await api.get(`/tasks/${task.id}/commissions`)) as unknown as { appointment_start: string; appointment_end: string }[];
	expect([booking.appointment_start, booking.appointment_end]).toEqual([inDays(20), inDays(22)]);
	expect(errors).toEqual([]);
});

test('on the phone a date is picked in a sheet', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const project = await api.project('Sheet');
	await context.addInitScript(() => localStorage.setItem('bee.locale', 'de'));
	await page.goto(`/p/${project.key}/settings`);
	await page.getByRole('button', { name: /^Zieldatum/ }).tap();
	const sheet = page.getByRole('dialog', { name: 'Zieldatum' });
	await sheet.getByRole('button', { name: /^Morgen/ }).tap();
	await expect(sheet).toBeHidden();
	await expect(page.getByRole('button', { name: /^Zieldatum/ })).toContainText(german(inDays(1)));
	await context.close();
});
