import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock } from '$lib/dev/mock';
import { i18n } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import { goto, setUrl } from '../../test/app-mocks';
import Login from './+page.svelte';

vi.mock('$app/state', async () => (await import('../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../test/app-mocks')).navigation);

beforeEach(() => {
	i18n.set('en');
	session.expire();
	goto.mockClear();
});

describe('/login', () => {
	it('offers the identity provider and keeps return_to', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, oidc: true, devAuth: false }).fetch);
		setUrl('/login?return_to=%2Fp%2FBAD%2Ftodo');
		render(Login);
		const link = await screen.findByRole('link', { name: 'Sign in' });
		expect(link).toHaveAttribute('href', '/auth/login?return_to=%2Fp%2FBAD%2Ftodo');
		expect(screen.queryByLabelText('E-mail')).toBeNull();
	});

	it('never returns to another site', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, oidc: true, devAuth: false }).fetch);
		setUrl('/login?return_to=%2F%2Fevil.example');
		render(Login);
		const link = await screen.findByRole('link', { name: 'Sign in' });
		expect(link).toHaveAttribute('href', '/auth/login?return_to=%2F');
	});

	it('signs in with the dev form when the server allows it', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, oidc: false, devAuth: true }).fetch);
		setUrl('/login?return_to=%2Fp%2FBAD%2Fboard');
		render(Login);
		await fireEvent.input(await screen.findByLabelText('Name'), {
			target: { value: 'Willi Wachs' }
		});
		await fireEvent.input(screen.getByLabelText('E-mail'), {
			target: { value: 'willi@example.org' }
		});
		await fireEvent.click(screen.getByRole('button', { name: 'Sign in as this person' }));
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/p/BAD/board', { replace: true }));
		expect(session.user?.name).toBe('Willi Wachs');
	});

	it('offers the people of the demo data, who keep their names', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, demo: true }).fetch);
		setUrl('/login');
		render(Login);
		const demo = await screen.findByRole('group', { name: 'People of the demo data' });
		await fireEvent.click(within(demo).getByRole('button', { name: 'Willi Wachs' }));
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/', { replace: true }));
		expect(session.user?.name).toBe('Willi Wachs');
	});

	it('goes straight on when already signed in', async () => {
		vi.stubGlobal('fetch', createMock().fetch);
		setUrl('/login');
		render(Login);
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/', { replace: true }));
	});

	it('explains a failed sign-in in both languages', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, oidc: true }).fetch);
		setUrl('/login?error=oidc_denied');
		const view = render(Login);
		expect(await screen.findByRole('alert')).toHaveTextContent(/cancelled or refused/);
		view.unmount();
		i18n.set('de');
		render(Login);
		expect(await screen.findByRole('alert')).toHaveTextContent(/abgebrochen oder vom/);
	});

	it('says so when sign-in is not set up or the server is down', async () => {
		vi.stubGlobal('fetch', createMock({ signedIn: false, oidc: false, devAuth: false }).fetch);
		setUrl('/login');
		const view = render(Login);
		expect(await screen.findByText('Sign-in is not set up')).toBeInTheDocument();
		view.unmount();
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => {
				throw new TypeError('Failed to fetch');
			})
		);
		render(Login);
		expect(await screen.findByText('The server does not answer')).toBeInTheDocument();
	});
});
