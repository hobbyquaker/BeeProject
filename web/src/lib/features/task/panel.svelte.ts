/** What the parts of the panel share. */
import { getContext, setContext } from 'svelte';
import { SvelteSet } from 'svelte/reactivity';
import { api, type Id, type Status, type TaskSummary } from '$lib/api';
import { isAllProjects, viewFromPath } from '$lib/components/shell';
import { afterStatus, settleStatus } from '$lib/features/contractors/taskdone';
import { t as core } from '$lib/i18n/index.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { taskPanel, type TaskSection } from '$lib/stores/taskPanel.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { parseTaskRef } from '$lib/utils/project';
import { page } from '$app/state';
import { TaskDetail } from './detail.svelte';
import { t as messages } from './messages';
import { rememberStatus, tickTarget } from './status';

/** `drawer`: over a view of the project (`?task=`). `page`: on its own (`/t/BAD-12`). */
export type PanelMode = 'drawer' | 'page';

export type SectionId =
	'decisions' | 'subtasks' | 'shopping' | 'commissions' | 'dependencies' | 'files';

/** Where a ref leads from here. A task of another project takes its project along, except where all are shown. */
export function taskLink(ref: string, mode: PanelMode, section?: TaskSection): string {
	const hash = section ? `#${section}` : '';
	if (mode === 'page') return `/t/${ref}${hash}`;
	const key = parseTaskRef(ref)?.key;
	if (!key || key === currentProject.key || isAllProjects(page.url.pathname))
		return taskPanel.href(ref, section);
	return `/p/${key}/${viewFromPath(page.url.pathname) ?? 'board'}?task=${encodeURIComponent(ref)}${hash}`;
}

/** Folded sections stay folded until the page is reloaded. */
const folded = new SvelteSet<string>();

export class Panel {
	readonly detail: TaskDetail;
	readonly mode: PanelMode;
	/** The menus the shortcuts open. */
	readonly menus = $state({
		status: false,
		priority: false,
		assignee: false,
		labels: false,
		start: false,
		due: false,
		watch: false
	});
	/** The subtask whose status menu is open. */
	subtaskMenu = $state<Id | null>(null);
	editingDescription = $state(false);
	composing = $state(false);
	/** Empty sections the user asked for. */
	readonly wanted = new SvelteSet<SectionId>();

	constructor(ref: string, mode: PanelMode) {
		this.detail = new TaskDetail(ref);
		this.mode = mode;
	}

	get canEdit(): boolean {
		return currentProject.canEdit;
	}
	href = (ref: string, section?: TaskSection): string => taskLink(ref, this.mode, section);

	isFolded(id: SectionId): boolean {
		return folded.has(`${this.detail.ref}/${id}`);
	}
	fold(id: SectionId, on: boolean) {
		const key = `${this.detail.ref}/${id}`;
		if (on) folded.add(key);
		else folded.delete(key);
	}

	/** Tick a task (this one or a subtask) off or on again. */
	async toggle(task: TaskSummary): Promise<void> {
		const status = tickTarget(task, currentProject.statuses);
		if (status) await this.setStatus(task, status);
	}

	/** Give a task (this one or a subtask) another status. */
	async setStatus(task: TaskSummary, status: Status): Promise<void> {
		const done = status.category === 'done';
		rememberStatus(task, status);
		const optimistic = { status_id: status.id, status_category: status.category };
		if (task.id !== this.detail.task?.id) {
			const undo = tasks.patch(task.id, optimistic);
			const saved = await this.detail.change(
				async () => {
					const answer = await api.tasks.update(task.id, { status_id: status.id });
					tasks.setDetail(answer);
					return answer;
				},
				{ undo }
			);
			if (saved) void settleStatus(task, saved);
			return;
		}
		const saved = await this.detail.update({ status_id: status.id }, optimistic);
		if (!saved) return;
		const note = await afterStatus(task, tasks.get(task.id) ?? { ...task, ...optimistic });
		if (done) announceDone(this, task, note);
	}
}

function announceDone(panel: Panel, task: TaskSummary, note: string | null) {
	toast.success(messages('panel.done', { ref: task.ref }), {
		description: note ?? undefined,
		duration: note ? 6000 : undefined,
		action: {
			label: core('common.undo'),
			run: () => {
				const now = tasks.get(task.id);
				if (now?.status_category === 'done') void panel.toggle(now);
			}
		}
	});
}

const KEY = Symbol('task-panel');
export const providePanel = (panel: Panel): Panel => setContext(KEY, panel);
export const usePanel = (): Panel => getContext<Panel>(KEY);
