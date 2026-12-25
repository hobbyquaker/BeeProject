import { fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createMock, type Mock } from '$lib/dev/mock';
import { settings, SettingsPage } from '$lib/features/settings';
import { i18n } from '$lib/i18n/index.svelte';
import { session } from '$lib/stores/session.svelte';
import { goto, setUrl } from '../../../test/app-mocks';
import AdminPage from './AdminPage.svelte';
import MailStatus from './MailStatus.svelte';

vi.mock('$app/state', async () => (await import('../../../test/app-mocks')).state);
vi.mock('$app/navigation', async () => (await import('../../../test/app-mocks')).navigation);

let mock: Mock;
beforeEach(async () => {
	mock = createMock();
	vi.stubGlobal('fetch', mock.fetch);
	i18n.set('en');
	goto.mockClear();
	await session.load(true);
	await settings.load();
});

describe('administration', () => {
	it('shows the installation to an admin', async () => {
		setUrl('/admin#instance');
		render(AdminPage);
		expect(await screen.findByText('v1.2.0')).toBeInTheDocument();
		expect(screen.getByTestId('settings-scope')).toHaveTextContent(/^For everybody who uses/);
	});

	it('tells everybody else where to go, and asks the server nothing', () => {
		session.user!.admin = false;
		setUrl('/admin#instance');
		const asked = vi.spyOn(globalThis, 'fetch');
		render(AdminPage);
		expect(screen.getByRole('link', { name: 'To your settings' })).toHaveAttribute(
			'href',
			'/settings'
		);
		expect(asked).not.toHaveBeenCalled();
	});

	it('is where the old address of its section leads', async () => {
		setUrl('/settings#assistant-admin');
		render(SettingsPage);
		await waitFor(() => expect(goto).toHaveBeenCalledWith('/admin#assistant', { replace: true }));
	});
});

describe('mail status', () => {
	const mail = {
		available: true,
		server: 'mail.example.org:587',
		from: 'bee@example.org',
		waiting: 0,
		failed: 0,
		last_sent_at: null,
		last_error: null
	};

	it('says what does not get out, and sends a test', async () => {
		const onsent = vi.fn();
		render(MailStatus, {
			mail: { ...mail, waiting: 3, last_error: 'smtp connect: connection refused' },
			onsent
		});
		expect(screen.getByText('Waiting to be sent')).toBeInTheDocument();
		expect(screen.getByText('smtp connect: connection refused')).toBeInTheDocument();
		expect(screen.queryByText('Could not be sent')).toBeNull();
		await fireEvent.click(screen.getByRole('button', { name: 'Send a test e-mail' }));
		expect(await screen.findByText(/On its way to maja@example.org/)).toBeInTheDocument();
		expect(onsent).toHaveBeenCalled();
	});

	it('has nothing to try without a mail server', () => {
		render(MailStatus, { mail: { ...mail, available: false, server: '', from: '' } });
		expect(screen.getByText('Not set up')).toBeInTheDocument();
		expect(screen.queryByRole('button')).toBeNull();
	});
});
