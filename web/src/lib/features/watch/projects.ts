/** Watching a whole project (D-29): shown at once, put back when the server refuses. */
import { api, type Project } from '$lib/api';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { toast } from '$lib/stores/toasts.svelte';

export async function watchProject(project: Project, on: boolean): Promise<void> {
	const latest = () =>
		projects.byId(project.id) ?? (currentProject.id === project.id ? currentProject.project : null);
	const show = (watching: boolean) => {
		const p = latest();
		if (p) projects.upsert({ ...p, watching });
	};
	show(on);
	try {
		await (on ? api.projects.watch(project.id) : api.projects.unwatch(project.id));
	} catch (e) {
		show(!on);
		toast.error(e);
	}
}
