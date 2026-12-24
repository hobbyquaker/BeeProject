/** Files on their way to the task, and those that did not make it. */
import { api, type Id } from '$lib/api';
import { errorMessage } from '$lib/utils/errors';
import type { TaskDetail } from './detail.svelte';
import { t } from './messages';

export interface Upload {
	key: number;
	file: File;
	error: string | null;
}

let next = 0;

export class Uploads {
	list = $state.raw<Upload[]>([]);
	constructor(readonly detail: TaskDetail) {}

	add(files: Iterable<File>, projectId: Id, taskId: Id) {
		for (const file of files)
			void this.#send({ key: next++, file, error: null }, projectId, taskId);
	}
	dismiss(upload: Upload) {
		this.list = this.list.filter((u) => u.key !== upload.key);
	}

	async #send(upload: Upload, projectId: Id, taskId: Id) {
		this.list = [...this.list, upload];
		if (upload.file.size === 0) return this.#fail(upload, t('files.empty'));
		const saved = await this.detail.change(
			() => api.attachments.upload(projectId, upload.file, taskId),
			{
				onerror: (e) => {
					this.#fail(upload, errorMessage(e));
					return true;
				}
			}
		);
		if (!saved) return;
		this.detail.addAttachment(saved);
		this.dismiss(upload);
	}
	#fail(upload: Upload, error: string) {
		this.list = this.list.map((u) => (u.key === upload.key ? { ...u, error } : u));
	}
}
