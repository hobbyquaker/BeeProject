/**
 * Quick capture: a task from just a title, with a picture if there is one. The text stays until the
 * task is saved, so closing the sheet by accident loses nothing.
 */
import { api, type Id, type Status, type TaskSummary } from '$lib/api';
import { createBefore } from '$lib/features/board/actions';
import { projectOf } from '$lib/stores/allProjects.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';

/** A captured task should show up under "To do": the first ready column, else the first one. */
export function captureStatus(statuses: readonly Status[]): Status | undefined {
	return statuses.find((s) => s.category === 'ready') ?? statuses[0];
}

export interface Picture {
	file: File;
	/** An object URL for the preview. */
	url: string;
}

/** The board says where a new task goes; without it, to the end of its column. */
export interface CaptureFrom {
	/** The project it goes to, if not the open one. */
	projectId?: Id;
	/** The status it has in another project, when one is chosen in the sheet. */
	statusIn?: (projectId: Id) => Id | undefined;
	/** The card it should stand in front of, asked when it is saved. */
	before?: (statusId: Id) => Id | null;
	created?: (task: TaskSummary) => void;
	/** It becomes a subtask of this task, at the end of its list. */
	parent?: TaskSummary;
}

class Capture {
	open = $state(false);
	title = $state('');
	projectId = $state<Id | null>(null);
	statusId = $state<Id | null>(null);
	mine = $state(true);
	pictures = $state.raw<Picture[]>([]);
	saving = $state(false);
	/** The task it will be a subtask of. */
	parent = $state.raw<TaskSummary | null>(null);

	#from: CaptureFrom = {};

	/** Open the sheet; `statusId` preselects a column (the one on screen). */
	start(statusId?: Id, from: CaptureFrom = {}): void {
		this.#from = from;
		this.parent = from.parent ?? null;
		this.projectId = from.parent?.project_id ?? from.projectId ?? currentProject.id;
		this.statusId = statusId ?? this.#firstStatus();
		this.mine = true;
		this.open = true;
	}

	#firstStatus(): Id | null {
		return captureStatus(projectOf(this.projectId)?.statuses ?? [])?.id ?? null;
	}
	/** Another project has other columns: the one that corresponds, as the board knows it. */
	choose(projectId: Id): void {
		this.projectId = projectId;
		this.statusId = this.#from.statusIn?.(projectId) ?? this.#firstStatus();
	}

	add(files: Iterable<File>): void {
		const next = [...files]
			.filter((f) => f.type.startsWith('image/') || /\.(heic|heif)$/i.test(f.name))
			.map((file) => ({ file, url: URL.createObjectURL(file) }));
		this.pictures = [...this.pictures, ...next];
	}
	remove(picture: Picture): void {
		URL.revokeObjectURL(picture.url);
		this.pictures = this.pictures.filter((p) => p !== picture);
	}

	/**
	 * Create the task, then attach the pictures. Throws if the task could not be created; a picture
	 * that fails comes back in `failed`, the task is there all the same.
	 */
	async save(assigneeId: Id | null): Promise<{ task: TaskSummary; failed: unknown[] } | null> {
		const { projectId } = this;
		const title = this.title.trim();
		if (!title || projectId === null || this.saving) return null;
		this.saving = true;
		try {
			const from = this.#from;
			const before = this.statusId === null ? null : (from.before?.(this.statusId) ?? null);
			const data = {
				title,
				status_id: this.statusId ?? undefined,
				parent_id: from.parent?.id,
				assignee_ids: assigneeId === null ? undefined : [assigneeId]
			};
			const task = await createBefore(projectId, data, before);
			tasks.setDetail(task);
			from.created?.(task);
			const failed: unknown[] = [];
			for (const p of this.pictures) {
				try {
					await api.attachments.upload(projectId, p.file, task.id);
				} catch (e) {
					failed.push(e);
				}
				URL.revokeObjectURL(p.url);
			}
			this.title = '';
			this.pictures = [];
			this.open = false;
			return { task, failed };
		} finally {
			this.saving = false;
		}
	}
}

export const capture = new Capture();
