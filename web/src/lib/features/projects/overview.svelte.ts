/**
 * What the overview shows beyond `projects.list`: the archived projects. The people of each
 * project come with the list itself (`Project.members`).
 */
import { api, type Id, type Project } from '$lib/api';

let archived = $state<Project[]>([]);
let archivedSeq = 0;

export const overview = {
	get archived(): readonly Project[] {
		return archived;
	},
	async loadArchived(): Promise<void> {
		const mine = ++archivedSeq;
		try {
			const list = await api.projects.list({ archived: true });
			if (mine === archivedSeq) archived = list.sort((a, b) => a.name.localeCompare(b.name));
		} catch {
			// The toggle stays as it was.
		}
	},
	dropArchived(id: Id) {
		archivedSeq++;
		archived = archived.filter((p) => p.id !== id);
	}
};
