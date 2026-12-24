<script lang="ts">
	/**
	 * A project on the phone. Loading it and the task over everything (`?task=BAD-12`) are the same
	 * as on the desktop, where the drawer fills a narrow screen.
	 */
	import type { Snippet } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import CaptureSheet from '$lib/features/mobile/CaptureSheet.svelte';
	import { isProjectView, phoneView, sameInBoth } from '$lib/features/mobile/layout';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import ProjectLayout from '../../p/[key]/+layout.svelte';

	let { children }: { children: Snippet } = $props();

	// Only a project that exists is worth remembering.
	$effect(() => {
		const key = currentProject.project?.key;
		if (!key || key !== page.params.key?.toUpperCase()) return;
		phone.project.value = key;
		// A link to a task names some view; it is not where one was.
		const view = phoneView(page.url.pathname);
		if (isProjectView(view) && !page.url.searchParams.has('task')) phone.rememberView(key, view);
	});

	// The subtasks in the rows come from these.
	$effect(() => {
		const id = currentProject.id;
		if (id !== null) void tasks.loadProject(id).catch(() => {});
	});

	// Closing a task that was opened from here is going back. Otherwise the phone's own "back"
	// would open it again.
	let openedHere = false;
	afterNavigate((nav) => {
		if (nav.shallow) return; // the assistant over it
		const had = nav.from?.url.searchParams.has('task') ?? false;
		const has = nav.to?.url.searchParams.has('task') ?? false;
		if (!has || had) openedHere = false;
		else {
			// Also from a page of the wiki that names the task: closing it leads back to the page.
			const from = nav.from?.url.pathname ?? '';
			openedHere = nav.type !== 'popstate' && (from === nav.to?.url.pathname || sameInBoth(from));
		}
	});
	$effect(() =>
		taskPanel.onClose(async (without) => {
			if (openedHere) history.back();
			else await goto(without, { reset: false, replace: true });
		})
	);
</script>

<ProjectLayout>{@render children()}</ProjectLayout>
{#if currentProject.canEdit}<CaptureSheet />{/if}
