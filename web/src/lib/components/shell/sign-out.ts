/** Leaving: this browser only, or every session of the user. */
import { goto } from '$app/navigation';
import { confirm, toast } from '$lib/components/ui';
import { push } from '$lib/features/push/push.svelte';
import { ticks } from '$lib/features/shopping/ticks.svelte';
import { t } from '$lib/i18n/index.svelte';
import { live } from '$lib/stores/live.svelte';
import { session } from '$lib/stores/session.svelte';
import { errorMessage } from '$lib/utils/errors';

/**
 * Signing out removes what this device keeps, also ticks from the shop that were not sent yet: those go
 * first. Without a connection there is no signing out anyway, the session would go on.
 */
async function ticksSent(): Promise<boolean> {
	await ticks.flush();
	if (ticks.pending.length === 0) return true;
	toast.error(t('error.network'));
	return false;
}

export async function signOut() {
	if (!(await ticksSent())) return;
	try {
		await session.logout();
	} catch (e) {
		// Without a connection the session would go on: say so, and stay.
		toast.error(errorMessage(e));
		return;
	}
	live.stop();
	void push.leave();
	await goto('/login');
}

export async function signOutEverywhere() {
	const ok = await confirm({
		title: t('user.signOutAll.title'),
		body: t('user.signOutAll.body'),
		confirmLabel: t('user.signOutAll')
	});
	if (!ok || !(await ticksSent())) return;
	try {
		await session.logoutAll();
	} catch (e) {
		// The other sessions go on: say so instead of showing the login page as if all was done.
		toast.error(errorMessage(e));
		return;
	}
	live.stop();
	void push.leave();
	await goto('/login');
}
