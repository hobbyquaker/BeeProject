/** What the menus of a page do, wherever they are. */
import { goto } from '$app/navigation';
import { page as route } from '$app/state';
import { api } from '$lib/api';
import { confirm, toast } from '$lib/components/ui';
import { t } from './messages';
import { pageHref } from './text';
import { countBelow, followMove, isWithin, parentPath, type Place } from './tree';
import { wiki } from './wiki.svelte';

/** The page that is open, by its path in the address. */
const openPath = () => route.params.path ?? '';

export async function deletePage(path: string, title: string) {
	const node = wiki.index.get(path)?.node;
	const below = node ? countBelow(node) : 0;
	const ok = await confirm({
		title: t('delete.title', { title }),
		body: below ? t('delete.bodyBelow', { count: below }) : t('delete.body'),
		confirmLabel: t('action.delete'),
		danger: true
	});
	if (!ok) return;
	try {
		const here = isWithin(openPath(), path);
		if (here) await goto(parentPath(path) ? pageHref(parentPath(path)) : '/wiki');
		await api.wiki.remove(path);
		void wiki.load();
		toast.success(t('delete.done', { title }), {
			duration: 8000,
			action: { label: t('delete.undo'), run: () => void undelete(path, here) }
		});
	} catch (e) {
		toast.error(e);
	}
}

/** Bring back a deleted page with what was deleted along with it. */
export async function undelete(path: string, open = true, revision?: string) {
	try {
		revision ??= (await api.wiki.history(path, { limit: 1 }))[0]?.revision;
		if (!revision) return;
		const page = await api.wiki.restore(path, revision);
		void wiki.load();
		toast.success(t('delete.restored', { title: page.title }));
		if (open) await goto(pageHref(page.path));
	} catch (e) {
		toast.error(e);
	}
}

/** Move a page and stay on the page that is open, whatever its path is afterwards. */
export async function movePage(path: string, place: Place): Promise<boolean> {
	const to = await wiki.move(path, place);
	if (to === null) return false;
	const here = openPath();
	if (to !== path && isWithin(here, path))
		await goto(pageHref(followMove(here, path, to)) + route.url.search, {
			replace: true,
			reset: false
		});
	return true;
}

export async function copyLink(path: string, hash = '') {
	await navigator.clipboard?.writeText(location.origin + pageHref(path) + hash);
	toast.success(t(hash ? 'page.anchorCopied' : 'action.copied'));
}
