import { expect, test, type Page } from '@playwright/test';
import { addSection, type Api, column, panel, phone, type Project, secondUser, signIn, watchForErrors } from './helpers';

type Json = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

const inDays = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString().slice(0, 10);
/** Yesterday as yyyy-mm-dd: an appointment that is over can be marked as done. */
const yesterday = inDays(-1);

// A booking from the first idea to the payment, all in the task panel: created without a title
// (items 46 and 48), stepped through its states, paid and un-paid.
test('a booking without a title goes from asked to done and paid', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Kitchen');
	const task = await api.task(project, 'Rewire the kitchen');
	const provider = `Volt ${project.key}`;
	const booking = async () => ((await api.get(`/tasks/${task.id}/commissions`)) as unknown as Json[])[0];

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await addSection(page, 'Booking');
	const section = panel(page).locator('[data-section="commissions"]');
	const form = section.locator('form');

	// Somebody new: typing the name offers to add them to the address book.
	await form.getByRole('combobox').first().fill(provider);
	await page.getByRole('option').first().click();
	await expect(form.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue(provider);
	await form.getByRole('combobox', { name: 'Kind of service' }).fill('Electrician');
	await form.locator('button[type="submit"]').click();

	// No title was typed: the booking is named by its provider.
	const card = section.getByRole('article');
	await expect(card.getByRole('heading')).toHaveText(provider);
	expect(await booking()).toMatchObject({ title: '', state: 'planned', contractor: { name: provider, trade: 'Electrician' } });

	const step = card.getByTestId('booking-step');
	const current = card.locator('[aria-current="step"]');
	const stages = card.getByRole('list').first().getByRole('listitem');
	const stageIndex = () => stages.evaluateAll((items) => items.findIndex((li) => li.getAttribute('aria-current') === 'step'));

	await expect(current).toHaveCount(1);
	expect(await stageIndex()).toBe(0);

	// asked
	await step.click();
	await expect.poll(stageIndex).toBe(1);
	// the quote
	await step.click();
	await card.getByRole('textbox').fill('1200');
	await card.locator('button[type="submit"]').click();
	await expect.poll(stageIndex).toBe(2);
	await expect(card).toContainText('€1,200');
	// booked
	await step.click();
	await expect.poll(stageIndex).toBe(3);
	// the appointment
	await step.click();
	await card.getByRole('combobox').first().fill(yesterday);
	await card.locator('button[type="submit"]').click();
	await expect.poll(async () => (await booking()).appointment_start).toBe(yesterday);
	// done, with what it cost in the end
	await step.click();
	await card.getByRole('textbox').first().fill('1250');
	await card.locator('button[type="submit"]').click();
	await expect.poll(stageIndex).toBe(4);
	expect(await booking()).toMatchObject({ state: 'done', quote_cents: 120000, final_cents: 125000, paid: false });

	// A part payment first, then the rest.
	await card.getByTestId('booking-payment').click();
	const payment = card.getByRole('form');
	await payment.getByRole('textbox').first().fill('250');
	await payment.locator('button[type="submit"]').click();
	await expect.poll(async () => (await booking()).paid_cents).toBe(25000);
	await expect(card.getByRole('list', { name: 'Payments' }).getByRole('listitem')).toHaveCount(1);
	await step.click();
	await expect.poll(async () => (await booking()).paid).toBe(true);
	await expect(step).toHaveCount(0);

	// "Not paid after all" takes the payments back.
	await card.getByRole('button', { name: /^More about/ }).click();
	await page.getByRole('menuitem', { name: 'Not paid after all' }).click();
	await expect.poll(async () => (await booking()).paid).toBe(false);
	await expect(step).toBeVisible();
	expect(errors).toEqual([]);
});

test('a booking as a subtask of its own, the provider and the overview', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Bath');
	const task = await api.task(project, 'Renovate the bathroom');
	const provider = await api.post('/contractors', { name: `Tiles ${project.key}`, trade: 'Tiler', phone: '0456 555 00 11' });

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	await addSection(page, 'Booking');
	const section = panel(page).locator('[data-section="commissions"]');
	const form = section.locator('form');
	await form.getByRole('combobox').first().fill(provider.name);
	await page.getByRole('option', { name: new RegExp(provider.name) }).first().click();
	await form.getByRole('checkbox').check({ force: true });
	// As a subtask it needs a name: that is the subtask's title.
	await form.locator('button[type="submit"]').click();
	await expect(form.getByRole('alert').or(form.locator('[aria-invalid="true"]')).first()).toBeVisible();
	await form.getByRole('textbox', { name: 'Name of the subtask' }).fill('Lay the tiles');
	await form.locator('button[type="submit"]').click();

	// The booking hangs on a new subtask, which other tasks can wait for.
	await expect
		.poll(async () => ((await api.get(`/projects/${project.id}/tasks?include_subtasks=true`)) as unknown as Json[]).map((t) => [t.title, t.parent_id]))
		.toContainEqual(['Lay the tiles', task.id]);
	const subtask = ((await api.get(`/projects/${project.id}/tasks?include_subtasks=true`)) as unknown as Json[]).find((t) => t.parent_id === task.id)!;
	const ofSubtask = async () => (await api.get(`/tasks/${subtask.id}/commissions`)) as unknown as Json[];
	await expect.poll(async () => (await ofSubtask()).length).toBe(1);
	const bookings = await ofSubtask();
	expect(bookings[0].contractor.id).toBe(provider.id);
	expect((await api.get(`/tasks/${task.id}/commissions`)) as unknown as Json[]).toHaveLength(0);
	// The parent's panel still shows it, under its subtask.
	await expect(section).toContainText('Lay the tiles');
	await expect(section).toContainText(provider.name);

	// The overview of the project: what to do next, and the booking under its task.
	await page.goto(`/p/${project.key}/contractors`);
	const main = page.getByRole('main');
	await expect(main.getByRole('tab').first()).toHaveAttribute('aria-selected', 'true');
	await expect(main.locator('section, [role="region"]').first()).toBeVisible();
	await expect(main.getByRole('link', { name: /Renovate the bathroom: Lay the tiles/ }).first()).toBeVisible();
	await expect(main.getByRole('button', { name: new RegExp(provider.name) }).first()).toBeVisible();

	// The address book, for all projects: the provider's dialog, edited there.
	await main.getByRole('tab').nth(1).click();
	await expect(page).toHaveURL(/view=book/);
	await main.getByRole('searchbox').fill(provider.name);
	await expect(main.getByRole('listitem')).toHaveCount(1);
	await main.getByRole('listitem').getByRole('button').first().click();
	const dialog = page.getByRole('dialog', { name: provider.name });
	await expect(dialog.getByRole('link', { name: /Lay the tiles/ })).toBeVisible();
	await dialog.getByRole('button', { name: 'Edit' }).click();
	const edit = page.getByRole('dialog').last();
	await edit.getByRole('textbox', { name: 'Contact person' }).fill('Cem Aydin');
	await edit.getByRole('textbox', { name: 'Contact person' }).press('Enter');
	await expect.poll(async () => ((await api.get('/contractors')) as unknown as Json[]).find((c) => c.id === provider.id)!.contact_person).toBe('Cem Aydin');
	await expect(main.getByRole('listitem')).toContainText('Cem Aydin');
	// Somebody with a booking cannot be removed from the address book.
	expect((await context.request.delete(`/api/v1/contractors/${provider.id}`, { headers: { Origin: baseURL! } })).status()).toBe(409);
	expect(errors).toEqual([]);
});

/** A task with somebody booked for it. */
async function booked(api: Api, project: Project, title: string, fields: Json = {}, commission: Json = {}) {
	const task = await api.task(project, title, fields);
	const provider = await api.post('/contractors', { name: `Painter ${task.ref}` });
	const booking = await api.post(`/tasks/${task.id}/commissions`, { contractor_id: provider.id, state: 'commissioned', ...commission });
	return {
		task,
		provider: provider.name as string,
		booking,
		state: async () => ((await api.get(`/tasks/${task.id}/commissions`)) as unknown as Json[]).find((c) => c.id === booking.id)!.state as string,
		done: async () => (await api.get(`/tasks/${task.id}`)).status_category === 'done'
	};
}
const question = (page: Page, provider: string) => page.getByRole('dialog', { name: `Is the work of ${provider} done too?` });

// Item 62: the craftsman came earlier than planned.
test('booked work is marked as done before its appointment, which then is no longer coming up', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Hall');
	const { task, provider, state } = await booked(api, project, 'Paint the hall', {}, { appointment_start: inDays(9) });
	const agenda = page.getByRole('region', { name: 'Coming up' });

	await page.goto(`/p/${project.key}/contractors`);
	await expect(agenda.getByRole('link')).toContainText(provider);
	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const card = panel(page).locator('[data-section="commissions"]').getByRole('article');
	await card.getByTestId('booking-done').click();
	await card.locator('button[type="submit"]').click();
	await expect.poll(state).toBe('done');
	await expect(card).toContainText('Was planned for');
	await expect(card.getByTestId('booking-done')).toHaveCount(0);
	await page.goto(`/p/${project.key}/contractors`);
	await expect(agenda).toContainText('No appointments yet');
	expect(errors).toEqual([]);
});

test('a requested quote waits, and comes back to do when it is there', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Roof');
	const { provider, booking } = await booked(api, project, 'Repair the roof', {}, { state: 'requested' });
	await page.goto(`/p/${project.key}/todo`);
	const waiting = page.getByRole('region', { name: 'Waiting for service providers' });
	await expect(waiting.getByRole('article')).toContainText(`Quote requested from ${provider} today`);
	await expect(page.getByRole('list', { name: /What to do next/ }).getByRole('article')).toHaveCount(0);
	// The bookings overview says the same: only wait.
	await page.goto(`/p/${project.key}/contractors`);
	await expect(page.getByRole('region', { name: 'What to do next' })).toContainText('Nothing to do right now');

	await page.goto(`/p/${project.key}/todo`);
	await expect(waiting).toBeVisible();
	await api.patch(`/commissions/${booking.id}`, { state: 'quoted', quote_cents: 90000 });
	await expect(waiting).toHaveCount(0);
	await expect(page.getByRole('list', { name: /What to do next/ }).getByRole('article')).toContainText(`Quote from ${provider}: take it?`);
	expect(errors).toEqual([]);
});

test('ticking a task off asks about its booking, wherever it is ticked', async ({ page, context, browser, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const other = await secondUser(browser, baseURL!);
	const project = await api.project('Stairs', [await api.userId('jonas@example.org')]);
	const undo = () => page.locator('[data-toaster]').getByRole('button', { name: 'Undo' }).last().click();

	await test.step('the head of the panel: yes, and the undo takes both back; the other session follows', async () => {
		const x = await booked(api, project, 'Paint the stairs', {}, { appointment_start: inDays(5) });
		await other.page.goto(`/p/${project.key}/board?task=${x.task.ref}`);
		const theirs = panel(other.page).locator('[data-section="commissions"]').getByRole('article').locator('[aria-current="step"]');
		await expect(theirs).toContainText('Booked');
		await page.goto(`/p/${project.key}/board?task=${x.task.ref}`);
		await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
		await expect(question(page, x.provider)).toContainText('no longer be listed as coming up');
		await question(page, x.provider).getByRole('button', { name: 'Mark as done' }).click();
		await expect.poll(x.state).toBe('done');
		await expect(theirs).toContainText('Done');
		await undo();
		await expect.poll(x.state).toBe('commissioned');
		expect(await x.done()).toBe(false);
		await expect(theirs).toContainText('Booked');
	});

	await test.step('a row of the todo view: no leaves the booking', async () => {
		const x = await booked(api, project, 'Oil the steps', { priority: 'urgent' }, { appointment_start: yesterday });
		await page.goto(`/p/${project.key}/todo`);
		await page.getByRole('article').filter({ hasText: 'Oil the steps' }).getByRole('button', { name: `Mark ${x.task.ref} as done` }).click();
		await question(page, x.provider).getByRole('button', { name: 'Not yet' }).click();
		await expect.poll(x.done).toBe(true);
		expect(await x.state()).toBe('commissioned');
	});

	await test.step('a subtask on a board card, and a card moved to Done', async () => {
		const parent = await api.task(project, 'Banister');
		const x = await booked(api, project, 'Weld the banister', { parent_id: parent.id });
		await page.goto(`/p/${project.key}/board`);
		await page.getByRole('radio', { name: 'On the card' }).click();
		const row = column(page, 'Ready').getByRole('list', { name: new RegExp(parent.ref) });
		await row.getByRole('checkbox').click();
		await question(page, x.provider).getByRole('button', { name: 'Mark as done' }).click();
		await expect.poll(x.state).toBe('done');
		await undo();
		await expect.poll(x.state).toBe('commissioned');
		await expect.poll(x.done).toBe(false);

		const y = await booked(api, project, 'Sand the floor');
		await page.goto(`/p/${project.key}/board`);
		await column(page, 'Ready').locator(`[data-card-id="${y.task.id}"]`).getByRole('button', { name: new RegExp(`${y.task.ref}`) }).last().click();
		await page.getByRole('menuitem', { name: /Done/ }).first().click();
		await question(page, y.provider).getByRole('button', { name: 'Mark as done' }).click();
		await expect.poll(y.state).toBe('done');
	});

	await test.step('an open quote: turned down only when one says so, and the undo opens it again', async () => {
		const x = await booked(api, project, 'New carpet', { priority: 'urgent' }, { state: 'quoted', quote_cents: 90000 });
		const row = page.getByRole('article').filter({ hasText: 'New carpet' });
		const ask = page.getByRole('dialog', { name: `Turn down ${x.provider} too?` });
		await page.goto(`/p/${project.key}/todo`);
		await row.getByRole('button', { name: `Mark ${x.task.ref} as done` }).click();
		await expect(ask).toContainText(`${x.provider} (quote: €900)`);
		await ask.getByRole('button', { name: 'Mark as turned down' }).click();
		await expect.poll(x.state).toBe('rejected');
		await undo();
		await expect.poll(x.state).toBe('quoted');
		await expect.poll(x.done).toBe(false);
		await row.getByRole('button', { name: `Mark ${x.task.ref} as done` }).click();
		await ask.getByRole('button', { name: 'Leave open' }).click();
		await expect.poll(x.done).toBe(true);
		expect(await x.state()).toBe('quoted');
		// The overview does not ask to accept it any more.
		await page.goto(`/p/${project.key}/contractors`);
		await expect(page.getByRole('heading', { name: `Still to turn down: ${x.provider}` })).toBeVisible();
	});

	await test.step('booked work and an open quote: one question, and a box to tick', async () => {
		const x = await booked(api, project, 'Fix the lamp');
		await api.post(`/tasks/${x.task.id}/commissions`, { title: 'Wiring', state: 'requested' });
		const states = async () => ((await api.get(`/tasks/${x.task.id}/commissions`)) as unknown as Json[]).map((c) => c.state);
		await page.goto(`/p/${project.key}/board?task=${x.task.ref}`);
		await panel(page).getByRole('checkbox', { name: 'Mark as done', exact: true }).click();
		const box = question(page, x.provider).getByRole('checkbox', { name: 'Also mark as turned down: Wiring (quote requested)' });
		await expect(box).not.toBeChecked();
		await box.click();
		await question(page, x.provider).getByRole('button', { name: 'Mark as done' }).click();
		await expect.poll(states).toEqual(['done', 'rejected']);
		await undo();
		await expect.poll(states).toEqual(['commissioned', 'requested']);
	});
	expect(errors).toEqual([]);
	await other.context.close();
});

test('on the phone: ticking off asks about the two bookings of a task at once', async ({ browser, baseURL }) => {
	const { context, page, api } = await phone(browser, baseURL!);
	const errors = watchForErrors(page);
	const project = await api.project('Kitchen');
	const x = await booked(api, project, 'New kitchen', {}, { appointment_start: yesterday });
	await api.post(`/tasks/${x.task.id}/commissions`, { title: 'Water', state: 'commissioned' });
	const states = async () => ((await api.get(`/tasks/${x.task.id}/commissions`)) as unknown as Json[]).map((c) => c.state);
	await page.goto(`/m/${project.key}/todo`);
	await page.getByRole('main').getByRole('article').first().getByRole('checkbox').click();
	const dialog = page.getByRole('dialog', { name: 'Are the 2 bookings done too?' });
	await expect(dialog).toContainText(x.provider);
	await dialog.getByRole('button', { name: 'Mark as done' }).click();
	await expect.poll(states).toEqual(['done', 'done']);
	await page.locator('[data-toaster]').getByRole('button', { name: 'Undo' }).last().click();
	await expect.poll(states).toEqual(['commissioned', 'commissioned']);
	await expect.poll(x.done).toBe(false);
	expect(errors).toEqual([]);
	await context.close();
});

test('an appointment can have a time, and the calendar shows it then', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	// Somebody of their own: a calendar link belongs to the person, and the calendar's tests expect Olga to have none.
	const api = await signIn(context, baseURL!, { name: 'Ida Brandt', email: 'ida.bookings@example.org' });
	const project = await api.project('Plumbing');
	const { task, provider } = await booked(api, project, 'Mend the pipe', {}, {});
	const later = await booked(api, project, 'Read the meter', {}, { appointment_start: inDays(6), appointment_start_time: '16:00' });
	const booking = async () => ((await api.get(`/tasks/${task.id}/commissions`)) as unknown as Json[])[0];

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const card = panel(page).locator('[data-section="commissions"]').getByRole('article');
	await card.getByTestId('booking-step').click();
	const time = card.getByRole('textbox', { name: 'Time' });
	const ends = card.getByRole('textbox', { name: 'Ends at' });
	await card.getByRole('combobox', { name: 'Date' }).fill(inDays(6));
	await time.fill('noon');
	await time.press('Enter');
	await expect(card.getByRole('alert')).toContainText('not a time of day');
	await time.fill('14');
	await ends.fill('13.30');
	await ends.press('Enter');
	await expect(card.getByRole('alert')).toContainText('after the start');
	await ends.fill('15.30');
	// Straight to the button: leaving the field must not move it away.
	await card.locator('button[type="submit"]').click();
	await expect.poll(async () => [(await booking()).appointment_start_time, (await booking()).appointment_end_time]).toEqual(['14:00', '15:30']);
	await expect(card).toContainText('14:00–15:30');

	// By the hour, in the overview and in the todo view.
	await page.goto(`/p/${project.key}/contractors`);
	const agenda = page.getByRole('region', { name: 'Coming up' }).getByRole('listitem');
	await expect(agenda).toHaveCount(2);
	await expect(agenda.first()).toContainText(provider);
	await expect(agenda.first()).toContainText('14:00–15:30');
	await expect(agenda.last()).toContainText(later.provider);
	await page.goto(`/p/${project.key}/todo`);
	await expect(page.getByRole('article').filter({ hasText: 'Mend the pipe' })).toContainText('14:00–15:30');

	const { url } = (await api.post('/me/calendar', {})) as unknown as { url: string };
	const feed = await (await context.request.get(new URL(new URL(url).pathname, baseURL!).href)).text();
	const event = feed.replaceAll('\r\n ', '').split('BEGIN:VEVENT').find((e) => e.includes(provider))!;
	expect(event).toMatch(/DTSTART:\d{8}T\d{4}00Z\r\nDTEND:\d{8}T\d{4}00Z\r\n/);

	// Without the day there is no time.
	await api.patch(`/commissions/${(await booking()).id}`, { appointment_start: null });
	expect(await booking()).toMatchObject({ appointment_start: null, appointment_start_time: null, appointment_end_time: null });
	expect(errors).toEqual([]);
});
