import { afterNavigate, goto } from '$app/navigation';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { sameInBoth } from './layout';

/**
 * Closing a task that was opened from the view below is going back; otherwise the phone's own "back"
 * would open it again. For the layouts of the phone that host the panel, while they are created.
 */
export function closeByGoingBack(): void {
	let openedHere = false;
	afterNavigate((nav) => {
		if (nav.shallow) return; // the assistant over it
		const had = nav.from?.url.searchParams.has('task') ?? false;
		const has = nav.to?.url.searchParams.has('task') ?? false;
		if (!has || had) openedHere = false;
		else {
			// Also from a page of the wiki that names the task: closing it leads back to the page.
			const from = nav.from?.url.pathname ?? '';
			openedHere = nav.type !== 'popstate' && (from === nav.to?.url.pathname || sameInBoth(from));
		}
	});
	$effect(() =>
		taskPanel.onClose(async (without) => {
			if (openedHere) history.back();
			else await goto(without, { reset: false, replace: true });
		})
	);
}
