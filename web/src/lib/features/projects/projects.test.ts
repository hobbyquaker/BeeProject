import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock, type Mock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { ui } from '$lib/stores/ui.svelte';
import Overview from '../../../routes/(app)/+page.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import { duplicateProject } from './duplicate-project.svelte';
import DuplicateProjectDialog from './DuplicateProjectDialog.svelte';
import NewProjectDialog from './NewProjectDialog.svelte';
import { GeneralForm } from './settings/general-form.svelte';
import LabelSettings from './settings/LabelSettings.svelte';
import MemberSettings from './settings/MemberSettings.svelte';
import StatusSettings from './settings/StatusSettings.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;

beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	ui.newProjectOpen = false;
	projects.reset();
	tasks.reset();
	currentProject.clear();
	setUrl('/');
	goto.mockClear();
	await session.load(true);
	await projects.load();
});

describe('overview', () => {
	it('shows the projects with countdown and people, and archived ones on demand', async () => {
		mock.data.projects.find((p) => p.key === 'GAR')!.archived = true;
		await projects.load(true);
		render(Overview);
		expect(screen.getByRole('link', { name: 'Badezimmer renovieren' })).toHaveAttribute(
			'href',
			'/p/BAD/board'
		);
		expect(screen.getByText(/Next big day: Hochzeit Anna & Ben/)).toBeInTheDocument();
		await waitFor(() =>
			expect(screen.getAllByRole('img', { name: 'Willi Wachs' })).toHaveLength(2)
		);
		expect(screen.queryByText('Garten & Hochbeet')).toBeNull();
		await fireEvent.click(await screen.findByRole('button', { name: 'Show archived (1)' }));
		expect(screen.getByText('Garten & Hochbeet')).toBeInTheDocument();
	});

	it('invites to start when there is nothing', async () => {
		mock.data.projects.length = 0;
		await projects.load(true);
		render(Overview);
		expect(screen.getByRole('heading', { name: 'Welcome, Maja!' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Plan a celebration' }));
		expect(ui.newProjectOpen).toBe(true);
	});
});

describe('new project', () => {
	it('suggests a free key, refuses a taken one and creates the project', async () => {
		render(NewProjectDialog);
		ui.newProjectOpen = true;
		const name = await screen.findByLabelText('Name');
		const key = screen.getByLabelText('Short key');
		const submit = screen.getByRole('button', { name: 'Create project' });
		expect(submit).toBeDisabled();
		await fireEvent.input(name, { target: { value: 'Garage' } });
		expect(key).toHaveValue('GAR2');
		await fireEvent.input(key, { target: { value: 'bad' } });
		expect(key).toHaveValue('BAD');
		expect(screen.getByRole('alert')).toBeInTheDocument();
		expect(submit).toBeDisabled();
		await fireEvent.input(key, { target: { value: 'grg' } });
		await fireEvent.click(submit);
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/p/GRG/board'));
		expect(projects.byKey('GRG')?.name).toBe('Garage');
	});
});

describe('duplicate a project', () => {
	it('sends what comes along, and opens the copy', async () => {
		render(DuplicateProjectDialog);
		const source = projects.byKey('GAR')!;
		duplicateProject.open(source);
		expect(await screen.findByLabelText('Name')).toHaveValue('Garten & Hochbeet (copy)');
		const key = screen.getByLabelText('Short key');
		expect(key).toHaveValue('GAR2');
		// Decisions and shopping lists hang on the tasks.
		await fireEvent.click(screen.getByRole('checkbox', { name: /^Tasks/ }));
		for (const name of [/^Decisions/, /^Shopping lists/]) {
			expect(screen.getByRole('checkbox', { name })).toBeDisabled();
			expect(screen.getByRole('checkbox', { name })).not.toBeChecked();
		}
		await fireEvent.input(key, { target: { value: 'g27' } });
		await fireEvent.click(screen.getByRole('button', { name: 'Duplicate' }));
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/p/G27/board'));
		expect(projects.byKey('G27')?.name).toBe('Garten & Hochbeet (copy)');
	});
});

describe('settings', () => {
	beforeEach(() => currentProject.load('BAD'));
	const project = () => currentProject.project!;

	it('general form: keeps edits when the project changes elsewhere', () => {
		const form = new GeneralForm(project());
		expect(form.dirty).toBe(false);
		form.values.target_date = '2027-01-01';
		form.sync({ ...project(), name: 'Neues Bad' });
		expect(form.values.name).toBe('Neues Bad');
		expect(form.update()).toEqual({ target_date: '2027-01-01' });
		form.values.target_date = '';
		expect(form.dirty).toBe(false);
	});

	it('columns: arrow keys on the grip reorder, the last done column is locked', async () => {
		const view = render(StatusSettings, { project: project() });
		expect(screen.queryByRole('button', { name: 'Delete “Done”' })).toBeNull();
		await fireEvent.keyDown(screen.getByRole('button', { name: /^Move “Idea”/ }), {
			key: 'ArrowDown'
		});
		expect(currentProject.statuses.map((s) => s.name).slice(0, 2)).toEqual([
			'To be refined',
			'Idea'
		]);
		// Leaving the page does not lose an order that waits to be sent.
		view.unmount();
		await waitFor(() =>
			expect(mock.data.projects.find((p) => p.key === 'BAD')!.statuses[1].name).toBe('Idea')
		);
	});

	it('labels: refuses a name twice', async () => {
		render(LabelSettings, { project: project() });
		await fireEvent.input(screen.getByLabelText('New label'), { target: { value: 'elektrik' } });
		expect(screen.getByRole('alert')).toHaveTextContent('already a label');
		expect(screen.getByRole('button', { name: 'Add label' })).toBeDisabled();
	});

	it('people: explains why the only owner stays, and shows roles only to others', async () => {
		const view = render(MemberSettings, { project: project() });
		expect(screen.getByText(/You are the only owner/)).toBeInTheDocument();
		expect(screen.getByRole('button', { name: 'Leave project' })).toBeDisabled();
		expect(screen.getByRole('button', { name: 'Remove Willi Wachs' })).toBeEnabled();
		view.unmount();
		render(MemberSettings, { project: { ...project(), role: 'viewer' } });
		expect(screen.queryByRole('button', { name: 'Remove Willi Wachs' })).toBeNull();
		expect(screen.getByText(/Only owners can change this/)).toBeInTheDocument();
	});
});
