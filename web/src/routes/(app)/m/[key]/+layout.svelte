<script lang="ts">
	/**
	 * A project on the phone. Loading it and the task over everything (`?task=BAD-12`) are the same
	 * as on the desktop, where the drawer fills a narrow screen.
	 */
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import CaptureSheet from '$lib/features/mobile/CaptureSheet.svelte';
	import { closeByGoingBack } from '$lib/features/mobile/closing.svelte';
	import { isProjectView, phoneView } from '$lib/features/mobile/layout';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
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

	closeByGoingBack();
</script>

<ProjectLayout>{@render children()}</ProjectLayout>
{#if currentProject.canEdit}<CaptureSheet />{/if}
