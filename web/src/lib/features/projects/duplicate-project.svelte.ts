/** Opens the dialog that duplicates a project: `duplicateProject.open(project)`. */
import type { Project } from '$lib/api';

let source = $state<Project | null>(null);
let isOpen = $state(false);

export const duplicateProject = {
	/** Stays while the dialog closes. */
	get source(): Project | null {
		return source;
	},
	get isOpen(): boolean {
		return isOpen;
	},
	set isOpen(v: boolean) {
		isOpen = v;
	},
	open(project: Project) {
		source = project;
		isOpen = true;
	}
};
