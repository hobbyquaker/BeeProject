/**
 * The task side panel is driven by the URL: `?task=BEE-42` on any project route opens it,
 * so it is deep-linkable and the back button closes it.
 *
 *   <a href={taskPanel.href(task.ref)}>…</a>     // a card that opens the panel
 *   <a href={taskPanel.href(task.ref, 'shopping')}>…</a>     // and shows that section of it
 *   taskPanel.open('BEE-42'); taskPanel.close();
 */
import { goto } from '$app/navigation';
import { page } from '$app/state';

/** The parts of a task a link can lead to, as the URL's hash. */
export const TASK_SECTIONS = ['decisions', 'shopping', 'commissions'] as const;
export type TaskSection = (typeof TASK_SECTIONS)[number];

/** The section a URL's hash names, `null` for anything else. */
export function sectionIn(hash: string): TaskSection | null {
	return TASK_SECTIONS.find((s) => hash === `#${s}`) ?? null;
}

function urlWith(ref: string | null, section?: TaskSection): string {
	const url = new URL(page.url.href);
	if (section) url.hash = section;
	else if (sectionIn(url.hash)) url.hash = '';
	if (ref) url.searchParams.set('task', ref);
	else url.searchParams.delete('task');
	return url.pathname + url.search + url.hash;
}

/** How the phone layout closes the panel (task 23); `null`: the default below. */
let closer: ((without: string) => Promise<void>) | null = null;

export const taskPanel = {
	/** The ref of the open task, or `null`. */
	get ref(): string | null {
		return page.url.searchParams.get('task');
	},
	/** The current page's URL with the panel open on this task, at one of its sections if asked for. */
	href(ref: string, section?: TaskSection): string {
		return urlWith(ref, section);
	},
	/** Open the panel. Going from one task to another replaces the history entry. */
	open(ref: string): Promise<void> {
		return goto(urlWith(ref), { reset: false, replace: page.url.searchParams.has('task') });
	},
	close(): Promise<void> {
		if (!page.url.searchParams.has('task')) return Promise.resolve();
		if (closer) return closer(urlWith(null));
		return goto(urlWith(null), { reset: false });
	},
	/** Close in another way: gets the URL without the panel. Returns the cleanup for `$effect`. */
	onClose(fn: (without: string) => Promise<void>): () => void {
		closer = fn;
		return () => {
			if (closer === fn) closer = null;
		};
	}
};
