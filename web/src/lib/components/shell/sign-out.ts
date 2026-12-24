/** Leaving: this browser only, or every session of the user. */
import { goto } from '$app/navigation';
import { confirm, toast } from '$lib/components/ui';
import { t } from '$lib/i18n/index.svelte';
import { live } from '$lib/stores/live.svelte';
import { session } from '$lib/stores/session.svelte';
import { errorMessage } from '$lib/utils/errors';

export async function signOut() {
	live.stop();
	await session.logout();
	await goto('/login');
}

export async function signOutEverywhere() {
	const ok = await confirm({
		title: t('user.signOutAll.title'),
		body: t('user.signOutAll.body'),
		confirmLabel: t('user.signOutAll')
	});
	if (!ok) return;
	try {
		await session.logoutAll();
	} catch (e) {
		// The other sessions go on: say so instead of showing the login page as if all was done.
		toast.error(errorMessage(e));
		return;
	}
	live.stop();
	await goto('/login');
}
