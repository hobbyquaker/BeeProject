/**
 * Live updates: one SSE connection per tab, started by the app layout. It keeps the shared
 * stores fresh on its own; a view only subscribes for what the stores do not hold:
 *
 *   onLive('task.detail_changed', (e) => { if (e.task_id === id) reload(); });   // in a component
 *   onLiveReconnect(() => reload());                                             // events were missed
 */
import { api, LiveClient, type LiveEvents, type LiveEventType, type LiveStatus } from '$lib/api';
import { allProjects } from './allProjects.svelte';
import { people } from './people.svelte';
import { currentProject, projects } from './projects.svelte';
import { session } from './session.svelte';
import { tasks } from './tasks.svelte';

let status = $state<LiveStatus>('idle');
const reconnectHandlers = new Set<() => void>();

const client = new LiveClient({
	onStatus: (s) => (status = s),
	onReconnect: () => {
		void projects.load(true);
		void currentProject.refresh();
		void tasks.reloadLoaded();
		if (allProjects.loaded) void allProjects.load(true);
		void people.refresh();
		for (const h of reconnectHandlers) h();
	},
	// Signed out elsewhere, or the session's time is up: the 401 of this request leads to the login.
	onRefused: () => void api.me().catch(() => {})
});

client.on('task.created', (e) => tasks.set(e.task));
client.on('task.updated', (e) => tasks.set(e.task));
client.on('task.deleted', (e) => tasks.remove(e.task_id));
client.on('project.updated', (e) => {
	void projects.load(true);
	if (currentProject.id === e.project_id) void currentProject.refresh();
	void allProjects.refresh(e.project_id);
});
client.on('project.deleted', (e) => {
	allProjects.remove(e.project_id);
	projects.remove(e.project_id);
	tasks.removeProject(e.project_id);
	if (currentProject.id === e.project_id) void currentProject.refresh();
});
client.on('user.updated', (e) => {
	people.apply(e.user);
	session.update(e.user);
});

export const live = {
	get status(): LiveStatus {
		return status;
	},
	start: () => client.start(),
	stop: () => client.stop(),
	/** Reconnect at once (after the device was asleep); reconnect handlers run. */
	wake: () => client.wake(),
	/** Subscribe outside a component; returns the unsubscribe function. */
	on: <K extends LiveEventType>(type: K, handler: (data: LiveEvents[K]) => void) =>
		client.on(type, handler),
	onReconnect(handler: () => void): () => void {
		reconnectHandlers.add(handler);
		return () => {
			reconnectHandlers.delete(handler);
		};
	}
};

/** Subscribe for the lifetime of the calling component (or effect). */
export function onLive<K extends LiveEventType>(
	type: K,
	handler: (data: LiveEvents[K]) => void
): void {
	$effect(() => client.on(type, handler));
}

/** Run after the connection came back, for the lifetime of the calling component. */
export function onLiveReconnect(handler: () => void): void {
	$effect(() => live.onReconnect(handler));
}
