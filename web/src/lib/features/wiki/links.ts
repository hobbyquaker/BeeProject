/** What `[[` and the link button of the editor offer: pages of the wiki and tasks. */
import { FileText, SquareCheck } from '@lucide/svelte';
import { api } from '$lib/api';
import type { LinksFn } from '$lib/features/markdown';
import { projects } from '$lib/stores/projects.svelte';
import { pageHref, pathText } from './text';
import { ancestors, findPages } from './tree';
import { wiki } from './wiki.svelte';

export const linkTargets: LinksFn = async (query, signal) => {
	const q = query.trim();
	const pages = findPages(wiki.index, q, q ? 6 : 8).map(({ node }) => ({
		title: node.title,
		href: pageHref(node.path),
		hint: pathText(ancestors(node.path).flatMap((p) => wiki.index.get(p)?.node ?? [])),
		icon: FileText
	}));
	if (q.length < 2) return pages;
	// Pages are known here; without the server the tasks are missing, not everything.
	const tasks = await api.tasks.search(q, { limit: 5, signal }).catch(() => []);
	return [
		...pages,
		...tasks.map((task) => ({
			title: task.title,
			href: `/t/${task.ref}`,
			hint: `${task.ref} · ${projects.byId(task.project_id)?.name ?? ''}`,
			icon: SquareCheck,
			// The number is a link to the task wherever it stands.
			insert: task.ref
		}))
	];
};
