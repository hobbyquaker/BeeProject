import { expect, test, type Page } from '@playwright/test';
import { column, newUser, panel, phone, signIn, watchForErrors } from './helpers';

/** Counts how often a page asks for the list of projects from now on. */
function listsAsked(page: Page) {
	const asked = { times: 0 };
	page.on('request', (r) => {
		if (r.method() === 'GET' && new URL(r.url()).pathname === '/api/v1/projects') asked.times++;
	});
	return asked;
}

test('the numbers of open tasks beside the projects are live', async ({ page, context, browser, baseURL }) => {
	const api = await signIn(context, baseURL!);
	const errors = watchForErrors(page);
	const nora = await newUser(browser, baseURL!, 'Nora');
	const handy = await phone(browser, baseURL!, nora);
	const project = await api.project('Numbers', [nora.id]);
	const task = await api.task(project, 'Paint the fence');
	await api.task(project, 'Mow the lawn');

	// Olga has the board open; Nora the wiki on the desktop, where no view holds tasks, and the switcher on the phone.
	await page.goto(`/p/${project.key}/board`);
	await nora.page.goto('/wiki');
	await handy.page.goto(`/m/${project.key}/todo`);
	await handy.page.getByRole('button', { name: /^Switch project/ }).tap();
	const row = nora.page.getByRole('navigation', { name: 'Main navigation' }).getByRole('link', { name: project.name });
	const tile = page.getByRole('region', { name: 'Project navigation' });
	const sheet = handy.page.getByRole('dialog').getByRole('link', { name: project.name });
	const shows = async (n: number) => {
		await expect(row).toHaveText(new RegExp(`${project.name}\\s*${n}$`));
		await expect(tile).toContainText(new RegExp(`· ${n} open task`));
		await expect(sheet).toContainText(new RegExp(`${n} open task`));
	};
	await shows(2);

	// Olga deletes one in her browser and takes it back.
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await panel(page).getByRole('button', { name: 'More' }).first().click();
	await page.getByRole('menuitem', { name: 'Delete task' }).click();
	await shows(1);
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(column(page, 'Ready').getByRole('link', { name: /Paint the fence/ })).toBeVisible();
	await shows(2);

	// Ticked off, open again, a new one, and one back from the trash.
	await api.patch(`/tasks/${task.id}`, { status_id: project.status['Done'] });
	await shows(1);
	await api.patch(`/tasks/${task.id}`, { status_id: project.status['Ready'] });
	await shows(2);
	const third = await api.task(project, 'Trim the hedge');
	await shows(3);
	await api.delete(`/tasks/${third.id}`);
	await shows(2);
	await api.post(`/trash/${third.id}/restore`);
	await shows(3);

	// A task is done when its last subtask is.
	const sub = await api.task(project, 'Sharpen the shears', { parent_id: third.id });
	await api.patch(`/tasks/${sub.id}`, { status_id: project.status['Done'] });
	await shows(2);

	// It is not needed when another option was chosen than the one it depends on.
	const decision = await api.post(`/tasks/${task.id}/decisions`, { question: 'Which colour?', options: [{ title: 'Green' }, { title: 'White' }] });
	const [green, white] = decision.options.map((o: { id: number }) => o.id);
	const buy = await api.task(project, 'Buy green paint');
	await api.post(`/tasks/${buy.id}/option-dependencies`, { option_id: green });
	await shows(3);
	await api.post(`/decisions/${decision.id}/decide`, { option_id: white });
	await shows(2);

	// Many at once cost one request.
	await nora.page.waitForTimeout(1000);
	const asked = listsAsked(nora.page);
	await Promise.all(Array.from({ length: 8 }, (_, i) => api.task(project, `Plant tree ${i + 1}`)));
	await shows(10);
	await nora.page.waitForTimeout(1000);
	expect(asked.times).toBe(1);

	expect(errors).toEqual([]);
	await handy.context.close();
	await nora.context.close();
});

test('the overview asks for the projects once', async ({ browser, baseURL }) => {
	// Somebody of their own: nothing the other tests do reaches this page.
	const { context, page, api } = await newUser(browser, baseURL!, 'Otto');
	const project = await api.project('Once');
	await page.goto('/');
	const card = page.getByRole('main').getByRole('listitem').filter({ hasText: project.name });
	await expect(card).toBeVisible();
	await page.waitForTimeout(1000);
	const asked = listsAsked(page);
	await api.task(project, 'Sweep the yard');
	await expect(card).toContainText('1 open task');
	await page.waitForTimeout(1000);
	expect(asked.times).toBe(1);
	await context.close();
});
