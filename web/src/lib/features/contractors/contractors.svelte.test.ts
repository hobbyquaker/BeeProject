import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { tick } from 'svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ConfirmHost } from '$lib/components/ui';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { setUrl } from '../../../test/app-mocks';
import ContractorsView from './ContractorsView.svelte';
import { suggestions } from './suggestions.svelte';
import TaskCommissions from './TaskCommissions.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
const taskId = (title: string) => mock.data.tasks.find((t) => t.title === title)!.id;
const states = () =>
	Object.fromEntries(mock.data.commissions.map((c) => [c.contractor?.name ?? '-', c.state]));

beforeEach(async () => {
	Element.prototype.animate ??= vi.fn(() => ({
		cancel() {},
		finished: Promise.resolve()
	})) as never;
	Element.prototype.scrollIntoView ??= vi.fn();
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	toast.clear();
	suggestions.reset();
	localStorage.clear();
	tasks.reset();
	projects.reset();
	currentProject.clear();
	setUrl('/p/FEST/contractors');
	await session.load(true);
	await currentProject.load('FEST');
});

describe('TaskCommissions', () => {
	it('compares the offers, books one, turns the others down and can take it back', async () => {
		render(ConfirmHost);
		render(TaskCommissions, { taskId: taskId('Caterer anfragen') });
		const offers = await screen.findAllByRole('article');
		expect(offers[0]).toHaveTextContent(/Tafelfreuden.*€3,890.*Cheapest/s);
		expect(offers[1]).toHaveTextContent('€270 more');
		await fireEvent.click(within(offers[1]).getByRole('button', { name: 'Take this one' }));
		const question = await screen.findByRole('dialog');
		await fireEvent.click(within(question).getByRole('button', { name: 'Mark as turned down' }));
		await waitFor(() =>
			expect(states()).toMatchObject({
				'Feldküche Sonnenschein': 'commissioned',
				Tafelfreuden: 'rejected'
			})
		);
		await waitFor(() => expect(toast.items).toHaveLength(1));
		toast.items[0].action!.run();
		await waitFor(() =>
			expect(states()).toMatchObject({
				'Feldküche Sonnenschein': 'quoted',
				Tafelfreuden: 'quoted'
			})
		);
	});

	it('keeps an open form when the task behind the prop is refreshed', async () => {
		let task = $state.raw({ id: taskId('Caterer anfragen') });
		render(TaskCommissions, {
			props: {
				get taskId() {
					return task.id;
				}
			}
		});
		await fireEvent.click(await screen.findByRole('button', { name: 'Another booking' }));
		await fireEvent.input(screen.getByLabelText(/^Name/), { target: { value: 'DJ' } });
		task = { id: task.id };
		await tick();
		expect(screen.getByLabelText(/^Name/)).toHaveValue('DJ');
	});

	it('takes a price as a sign that the quote is there', async () => {
		render(TaskCommissions, { taskId: taskId('Einladungen verschicken') });
		await fireEvent.click(await screen.findByRole('button', { name: 'Plan a booking' }));
		const quote = await screen.findByLabelText<HTMLInputElement>('Quote');
		await fireEvent.input(quote, { target: { value: '120,50' } });
		await fireEvent.change(quote);
		await fireEvent.submit(quote.form!);
		await waitFor(() =>
			expect(mock.data.commissions.at(-1)).toMatchObject({
				title: '',
				state: 'quoted',
				quote_cents: 12050
			})
		);
		// Without a title and a provider it says what is missing, not the task's title again.
		expect(await screen.findByRole('heading', { level: 4 })).toHaveTextContent('Nobody yet');
	});

	it('asks for the name of the subtask only where the booking has none', async () => {
		await tasks.loadProject(currentProject.id!);
		const parent = taskId('Einladungen verschicken');
		render(TaskCommissions, { taskId: parent });
		await fireEvent.click(await screen.findByRole('button', { name: 'Plan a booking' }));
		await fireEvent.click(screen.getByRole('checkbox', { name: /As a subtask of its own/ }));
		const name = await screen.findByLabelText<HTMLInputElement>('Name of the subtask');
		await fireEvent.submit(name.form!);
		expect(await screen.findByText('Give the subtask a name.')).toBeInTheDocument();
		await fireEvent.input(name, { target: { value: 'Print the cards' } });
		await fireEvent.submit(name.form!);
		expect(await screen.findByRole('list', { name: 'In subtasks' })).toHaveTextContent(
			'Print the cards'
		);
		const c = mock.data.commissions.at(-1)!;
		expect(c.title).toBe('');
		expect(mock.data.tasks.find((t) => t.id === c.task_id)).toMatchObject({
			title: 'Print the cards',
			parent_id: parent
		});
	});

	it('enters a deposit, then the rest, and takes back exactly the payment it added', async () => {
		render(TaskCommissions, { taskId: taskId('Location besichtigen') });
		const card = await screen.findByRole('article');
		expect(card).toHaveTextContent(/Anzahlung.*€500.*Still open.*€1,400/s);
		await fireEvent.click(within(card).getByRole('button', { name: 'Enter a payment' }));
		const cost = screen.getByLabelText<HTMLInputElement>('Amount');
		expect(cost).toHaveValue('1400.00');
		await fireEvent.input(cost, { target: { value: '600' } });
		expect(screen.getByText('€800 stays open')).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Part payment' }));
		await fireEvent.submit(cost.form!);
		const barn = () => mock.data.commissions.find((c) => c.title === 'Scheune mieten')!;
		await waitFor(() => expect(barn()).toMatchObject({ paid_cents: 110000, open_cents: 80000 }));
		expect(barn().payments.at(-1)).toMatchObject({ note: 'Part payment', amount_cents: 60000 });
		await waitFor(() => expect(toast.items).toHaveLength(1));
		toast.items[0].action!.run();
		await waitFor(() => expect(barn().payments.map((p) => p.note)).toEqual(['Anzahlung']));
	});

	it('makes the work a subtask of its own, shows it from the parent and takes it back', async () => {
		await tasks.loadProject(currentProject.id!);
		const parent = taskId('Location besichtigen');
		render(TaskCommissions, { taskId: parent });
		const { id } = mock.data.commissions.find((c) => c.title === 'Scheune mieten')!;
		const barn = () => mock.data.commissions.find((c) => c.id === id)!;
		await fireEvent.keyDown(
			await screen.findByRole('button', { name: 'More about Weingut Rebental' }),
			{
				key: 'Enter'
			}
		);
		await fireEvent.click(await screen.findByRole('menuitem', { name: 'Make it a subtask' }));
		const below = await screen.findByRole('list', { name: 'In subtasks' });
		expect(below).toHaveTextContent(/Weingut Rebental.*Scheune mieten.*€1,900/s);
		const sub = mock.data.tasks.find((t) => t.id === barn().task_id)!;
		expect(sub).toMatchObject({ parent_id: parent, status_category: 'ready' });
		expect(sub.due_date).toBe(barn().appointment_end);
		expect(barn()).toMatchObject({ title: '', payments: [{ note: 'Anzahlung' }] });
		toast.items[0].action!.run();
		await waitFor(() => expect(barn()).toMatchObject({ task_id: parent, title: 'Scheune mieten' }));
		await waitFor(() => expect(mock.data.tasks).not.toContain(sub));
	});

	it('offers to finish the task after its last booking, once', async () => {
		await tasks.loadProject(currentProject.id!);
		const id = taskId('Location besichtigen');
		render(TaskCommissions, { taskId: id });
		const done = async () => {
			await fireEvent.click(await screen.findByRole('button', { name: 'Done' }));
			await waitFor(() =>
				expect(mock.data.commissions.find((c) => c.task_id === id)!.state).toBe('done')
			);
		};
		await done();
		expect(await screen.findByRole('status')).toHaveTextContent('Is the task “Location');
		await fireEvent.click(screen.getByRole('button', { name: 'Mark the task as done' }));
		await waitFor(() => expect(tasks.get(id)!.status_category).toBe('done'));
		await waitFor(() => expect(screen.queryByRole('status')).toBeNull());
		toast.items.at(-1)!.action!.run();
		await waitFor(() => expect(tasks.get(id)!.status_category).not.toBe('done'));
		await fireEvent.click(screen.getByRole('button', { name: 'Booked' }));
		await waitFor(() => expect(toast.items.at(-1)!.message).toMatch(/is booked/));
		await done();
		await new Promise((r) => setTimeout(r, 50));
		expect(screen.queryByRole('status')).toBeNull();
	});

	it('offers a viewer nothing to change', async () => {
		currentProject.patch({ role: 'viewer' });
		render(TaskCommissions, { taskId: taskId('Caterer anfragen') });
		await screen.findByText('Tafelfreuden');
		expect(screen.queryByRole('button')).toBeNull();
	});
});

describe('ContractorsView', () => {
	it('says what to do next and what it will cost', async () => {
		render(ContractorsView, { projectId: currentProject.id! });
		const next = (await screen.findByRole('heading', { name: /What to do next/ })).parentElement!;
		expect(
			within(next)
				.getAllByRole('heading', { level: 3 })
				.map((h) => h.textContent)
		).toEqual(['Decide between 2 quotes']);
		expect(next).toHaveTextContent('€3,890 to €4,160');
		// 1,900 booked plus the cheapest quote
		expect(screen.getByText('Expected to cost in total').parentElement).toHaveTextContent('€5,790');
		const agenda = screen.getByRole('heading', { name: 'Coming up' }).parentElement!;
		expect(agenda).toHaveTextContent('Weingut Rebental');
	});

	it('asks for the final amount when something is paid', async () => {
		await currentProject.load('BAD');
		setUrl('/p/BAD/contractors');
		render(ContractorsView, { projectId: currentProject.id! });
		await fireEvent.click(await screen.findByRole('button', { name: 'Mark as paid' }));
		const cost = screen.getByLabelText<HTMLInputElement>('What did it cost in the end?');
		expect(cost).toHaveValue('380.00');
		await fireEvent.input(cost, { target: { value: '395' } });
		await fireEvent.submit(cost.form!);
		await waitFor(() =>
			expect(mock.data.commissions[0]).toMatchObject({ paid: true, final_cents: 39500 })
		);
		expect(await screen.findByText('Nothing to do right now')).toBeInTheDocument();
		// Undo removes the payment and nothing that came meanwhile.
		const c = mock.data.commissions[0];
		c.payments = [...c.payments, { ...c.payments[0], id: 9999, amount_cents: 700, note: 'tip' }];
		await waitFor(() => expect(toast.items).toHaveLength(1));
		toast.items[0].action!.run();
		await waitFor(() =>
			expect(c).toMatchObject({ paid: false, final_cents: null, open_cents: 37300 })
		);
		expect(c.payments.map((p) => p.note)).toEqual(['tip']);
	});

	it('filters from the URL', async () => {
		setUrl('/p/FEST/contractors?stage=booked');
		render(ContractorsView, { projectId: currentProject.id! });
		const list = (await screen.findByRole('heading', { name: 'All bookings' })).closest('section')!;
		expect(
			within(list)
				.getAllByRole('heading', { level: 3 })
				.map((h) => h.textContent)
		).toEqual(['Location besichtigen']);
	});

	it('shows the address book with a number to tap', async () => {
		setUrl('/p/FEST/contractors?view=book');
		render(ContractorsView, { projectId: currentProject.id! });
		expect(
			await screen.findByRole('link', { name: 'Call Tafelfreuden: 0456 5550177' })
		).toHaveAttribute('href', 'tel:04565550177');
		await fireEvent.click(screen.getByRole('button', { name: 'Details of Tafelfreuden' }));
		expect(await screen.findByText('Buffet für 80 Gäste')).toBeInTheDocument();
	});
});
