import { expect, test, type Page } from '@playwright/test';
import { newUser, phone, watchForErrors } from './helpers';

// The calendar subscription: one link, made in one's own settings, read without a session.

const field = (page: Page) => page.getByLabel('Your calendar link');

test('a calendar link: made, fetched by a calendar without a session, replaced and turned off', async ({ browser, baseURL, playwright }) => {
	const nora = await newUser(browser, baseURL!, 'Nora');
	const { page, api } = nora;
	const errors = watchForErrors(page);
	const project = await api.project('Harbour party');
	const task = await api.task(project, 'Hang up the lanterns', { due_date: '2027-06-11' });
	await api.patch(`/projects/${project.id}`, { target_date: '2027-06-12' });

	await page.goto('/settings');
	await page.getByRole('main').getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'Calendar' }).click();
	await page.getByRole('button', { name: 'Create calendar link' }).click();
	const first = await field(page).inputValue();
	expect(first).toMatch(new RegExp(`^${baseURL}/calendar/[\\w-]{43}\\.ics$`));

	// A calendar program: no cookies, no session.
	const program = await playwright.request.newContext();
	const read = async (url: string) => {
		const res = await program.get(url);
		return { status: res.status(), text: (await res.text()).replaceAll('\r\n ', '') };
	};
	const feed = await read(first);
	expect(feed.status).toBe(200);
	expect(feed.text).toContain('DTSTART;VALUE=DATE:20270611\r\nDTEND;VALUE=DATE:20270612\r\nSUMMARY:Hang up the lanterns\r\n');
	expect(feed.text).toContain(`URL:${baseURL}/t/${task.ref}\r\n`);
	expect(feed.text).toContain(`SUMMARY:${project.name} (Target date)`);

	await page.getByRole('switch', { name: 'Target dates of projects' }).click();
	await expect.poll(async () => (await read(first)).text).not.toContain('Target date');

	// The link is told once: after a reload there is only that it exists, and that it is used.
	await page.reload();
	await expect(page.getByText(/Last used by a calendar/)).toBeVisible();
	await expect(field(page)).toHaveCount(0);
	await page.getByRole('button', { name: 'New link' }).click();
	await page.getByRole('alertdialog').or(page.getByRole('dialog')).getByRole('button', { name: 'New link' }).click();
	await expect(field(page)).toBeVisible();
	const second = await field(page).inputValue();
	expect(second).not.toBe(first);
	expect((await read(first)).status).toBe(404);
	expect((await read(second)).text).not.toContain('Target date');

	await page.getByRole('button', { name: 'Turn off' }).click();
	await page.getByRole('alertdialog').or(page.getByRole('dialog')).getByRole('button', { name: 'Turn off' }).click();
	await expect(page.getByRole('button', { name: 'Create calendar link' })).toBeVisible();
	expect((await read(second)).status).toBe(404);
	expect(errors).toEqual([]);
	await program.dispose();
	await nora.context.close();
});

test('on an iPhone the link opens the calendar', async ({ browser, baseURL }) => {
	const { context, page } = await phone(browser, baseURL!);
	await page.addInitScript(() => Object.defineProperty(navigator, 'userAgent', { value: 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)' }));
	await page.goto('/settings#calendar');
	await page.getByRole('button', { name: 'Create calendar link' }).click();
	const link = page.getByRole('link', { name: 'Add to calendar' });
	await expect(link).toHaveAttribute('href', /^webcal:\/\/127\.0\.0\.1:\d+\/calendar\/[\w-]{43}\.ics$/);
	expect((await link.boundingBox())!.height).toBeGreaterThanOrEqual(44);
	await context.close();
});
