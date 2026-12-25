/**
 * What the person is looking at, sent with every message so that "why is this blocked?" is enough,
 * and shown above the input so that nobody has to guess what the assistant sees.
 */
import { page } from '$app/state';
import type { MessageContext } from '$lib/api';
import { isAllProjects, viewFromPath } from '$lib/components/shell/nav';
import { titleOf } from '$lib/features/task/title';
import { readDraft } from '$lib/features/task/drafts';
import { isWiki, wikiPage } from '$lib/features/mobile/layout';
import { readDraft as readPageDraft, NEW_PAGE } from '$lib/features/wiki/drafts';
import { wiki } from '$lib/features/wiki/wiki.svelte';
import { i18n, t as core } from '$lib/i18n/index.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { taskPanel } from '$lib/stores/taskPanel.svelte';
import { tasks } from '$lib/stores/tasks.svelte';

/** The server takes this many bytes of an unsaved text; the end of a longer one is left out. */
const MAX_DRAFT = 24_000;
function cut(text: string): string {
	const bytes = new TextEncoder().encode(text);
	if (bytes.length <= MAX_DRAFT) return text;
	return new TextDecoder().decode(bytes.subarray(0, MAX_DRAFT)).replace(/\ufffd+$/, '');
}

export type Where = 'task' | 'wiki' | 'todo' | 'shopping' | 'empty' | 'project' | 'other';

/** The open project; in a view over all projects only with a task of it. */
const openProject = () =>
	isAllProjects(page.url.pathname) && !taskPanel.ref ? null : currentProject.project;

function openTask(): string | null {
	return taskPanel.ref ?? (page.route.id?.endsWith('/t/[ref]') ? (page.params.ref ?? null) : null);
}

/** The path of the open wiki page; pages like the search start with an underscore. */
function wikiPath(): string | null {
	return wikiPage(page.url.pathname);
}

/** The unsaved text of the editor that is open: a page of the wiki, a task's description. */
function draft(ref: string | null, path: string | null): MessageContext['draft'] | null {
	let text: string | undefined;
	if (ref) {
		const task = tasks.byRef(ref);
		text = task && readDraft(task.id, 'description')?.text;
		return text ? { kind: 'task_description', text: cut(text) } : null;
	}
	if (!isWiki(page.url.pathname) || (path && !page.url.searchParams.has('edit'))) return null;
	const found = readPageDraft(path ?? NEW_PAGE);
	if (!found) return null;
	text = `# ${found.title}\n\n${found.body}`;
	return { kind: 'wiki_page', text: cut(text) };
}

export function messageContext(wikiAccess: boolean): MessageContext {
	const ref = openTask();
	const path = wikiPath();
	const inWiki = isWiki(page.url.pathname);
	// Where the assistant may not read the wiki it does not learn which page is open, either.
	const hidden = inWiki && !wikiAccess;
	const out: MessageContext = {
		path: hidden ? '/wiki' : page.url.pathname,
		lang: i18n.locale
	};
	const view = viewFromPath(page.url.pathname);
	if (view) out.view = view;
	const project = openProject();
	if (project) out.project = project.key;
	if (ref) out.task = ref;
	if (hidden) return out;
	if (path) out.wiki_page = path;
	const text = draft(ref, path);
	if (text) out.draft = text;
	return out;
}

/** The same in a few words, for the line above the input; null when there is nothing to say. */
export function seen(wikiAccess: boolean): { what: string; draft: boolean } | null {
	const ref = openTask();
	const path = wikiPath();
	const unsaved = draft(ref, path) !== null;
	if (ref) {
		const task = tasks.byRef(ref);
		return { what: task ? titleOf(task) : ref, draft: unsaved };
	}
	if (isWiki(page.url.pathname)) {
		if (!wikiAccess) return null;
		if (path) return { what: wiki.index.get(path)?.node.title ?? path, draft: unsaved };
		return unsaved ? { what: core('nav.wiki'), draft: true } : null;
	}
	if (isAllProjects(page.url.pathname)) return { what: core('nav.allProjects'), draft: false };
	const project = openProject();
	return project ? { what: project.name, draft: false } : null;
}

/** Where one is, for what an empty conversation suggests. */
export function where(wikiAccess: boolean): Where {
	if (openTask()) return 'task';
	if (isWiki(page.url.pathname)) return wikiAccess ? 'wiki' : 'other';
	const project = openProject();
	if (!project) return 'other';
	if (project.open_task_count === 0) return 'empty';
	const view = viewFromPath(page.url.pathname);
	return view === 'todo' || view === 'shopping' ? view : 'project';
}
