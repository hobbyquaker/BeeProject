import { expect, test } from '@playwright/test';
import { panel, signIn, watchForErrors } from './helpers';

// Bookings, decisions and shopping: each set up through the API and then used in the interface.

test('a booking gets a deposit', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Party');
	const task = await api.task(project, 'Book the venue');
	const venue = await api.post('/contractors', { name: `Barn ${project.key}`, trade: 'Venue' });
	const booking = await api.post(`/tasks/${task.id}/commissions`, {
		title: 'Barn with yard',
		contractor_id: venue.id,
		state: 'commissioned',
		quote_cents: 190000
	});

	await page.goto(`/p/${project.key}/board?task=${task.ref}`);
	const bookings = panel(page).getByRole('region', { name: 'Bookings', exact: true });
	await expect(bookings.getByRole('heading', { name: 'Barn with yard' })).toBeVisible();
	await bookings.getByRole('button', { name: 'Enter a payment' }).click();
	const form = bookings.getByRole('form', { name: 'Enter a payment' });
	// The form proposes what is still open.
	await expect(form.getByLabel('Amount')).toHaveValue('1900.00');
	await form.getByLabel('Amount').fill('500');
	await form.getByLabel('What for? (optional)').fill('Deposit');
	await form.getByRole('button', { name: 'Enter', exact: true }).click();

	await expect(bookings.getByRole('list', { name: 'Payments' }).getByRole('listitem')).toContainText(['Deposit']);
	await expect(bookings.getByRole('list', { name: 'Payments' })).toContainText('€500');
	await expect(bookings.getByText('Still open €1,400')).toBeVisible();

	const saved = (await api.get(`/tasks/${task.id}/commissions`)) as unknown as any[]; // eslint-disable-line @typescript-eslint/no-explicit-any
	expect(saved[0].id).toBe(booking.id);
	expect(saved[0]).toMatchObject({ paid_cents: 50000, open_cents: 140000, paid: false });
	expect(saved[0].payments[0]).toMatchObject({ amount_cents: 50000, note: 'Deposit' });
	// The project's costs count the deposit as spent and the rest as committed.
	expect(await api.get(`/projects/${project.id}/costs`)).toMatchObject({ spent_cents: 50000, committed_cents: 140000 });
	expect(errors).toEqual([]);
});

test('a decision is made in the review', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Wedding');
	const task = await api.task(project, 'Choose the caterer');
	const decision = await api.post(`/tasks/${task.id}/decisions`, {
		question: 'Which caterer?',
		options: [
			{ title: 'Menu in three courses', price_cents: 416000 },
			{ title: 'Buffet', price_cents: 389000 }
		]
	});

	await api.post(`/tasks/${task.id}/decisions`, { question: 'Band or DJ?', options: [{ title: 'Band' }, { title: 'DJ' }] });

	await page.goto(`/p/${project.key}/decisions`);
	await expect(page.getByRole('heading', { name: '2 decisions are waiting' })).toBeVisible();
	await page.getByRole('button', { name: 'Go through them' }).click();
	const review = page.getByRole('dialog', { name: 'Go through open decisions' });
	await expect(review.getByRole('heading', { name: 'Which caterer?' })).toBeVisible();
	// The options carry their prices, and the cheapest is named.
	await expect(review.getByText('€3,890')).toBeVisible();
	await expect(review.getByText('€270 more than the cheapest')).toBeVisible();
	await expect(review.getByRole('button', { name: 'Decide' })).toBeDisabled();
	// The radio button itself is drawn by its label.
	await review.getByText('Buffet', { exact: true }).click();
	await expect(review.getByRole('radio', { name: 'Buffet' })).toBeChecked();
	await review.getByRole('textbox', { name: 'Reason' }).fill('Everybody finds something they like.');
	await review.getByRole('button', { name: 'Decide' }).click();

	await expect
		.poll(async () => (await api.get(`/tasks/${task.id}/decisions`) as unknown as any[]).find((d) => d.id === decision.id)) // eslint-disable-line @typescript-eslint/no-explicit-any
		.toMatchObject({ id: decision.id, state: 'decided', chosen_option_id: decision.options[1].id, rationale: 'Everybody finds something they like.' });
	// The review goes on with the next question; that one stays open.
	await expect(review.getByRole('heading', { name: 'Band or DJ?' })).toBeVisible();
	await review.getByRole('button', { name: 'Stop for now' }).click();
	await expect(review).toBeHidden();
	await expect(page.getByRole('tab', { name: 'Decided 1' })).toBeVisible();
	await expect(page.getByRole('tab', { name: 'Open 1' })).toBeVisible();
	expect(errors).toEqual([]);
});

test('a shopping item is ticked off', async ({ page, context, baseURL }) => {
	const errors = watchForErrors(page);
	const api = await signIn(context, baseURL!);
	const project = await api.project('Garden');
	const task = await api.task(project, 'Build the raised bed');
	const item = await api.post(`/tasks/${task.id}/shopping-items`, { name: 'Larch boards', quantity: 12, unit_price_cents: 1450 });
	await api.post(`/tasks/${task.id}/shopping-items`, { name: 'Screws', quantity: 1, unit_price_cents: 2490 });

	await page.goto(`/p/${project.key}/shopping`);
	await expect(page.getByRole('button', { name: /To buy in total €198\.90 2 items/ })).toBeVisible();
	await page.getByRole('checkbox', { name: 'Larch boards: bought' }).check();

	await expect(page.getByRole('button', { name: /To buy in total €24\.90 1 item/ })).toBeVisible();
	await expect(page.getByRole('button', { name: /Bought €174\.00 1 item/ })).toBeVisible();
	await expect
		.poll(async () => (await api.get(`/tasks/${task.id}/shopping-items`) as unknown as any[]).find((i) => i.id === item.id).state) // eslint-disable-line @typescript-eslint/no-explicit-any
		.toBe('bought');
	expect(errors).toEqual([]);
});
