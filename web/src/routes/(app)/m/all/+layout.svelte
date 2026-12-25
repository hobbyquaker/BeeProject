<script lang="ts">
	/** All projects at once on the phone: the views of `/all` in the phone frame. */
	import { untrack, type Snippet } from 'svelte';
	import { page } from '$app/state';
	import { ALL, showsAll } from '$lib/components/shell';
	import AllProjects from '$lib/features/all/AllProjects.svelte';
	import CaptureSheet from '$lib/features/mobile/CaptureSheet.svelte';
	import { closeByGoingBack } from '$lib/features/mobile/closing.svelte';
	import { isProjectView, phoneView } from '$lib/features/mobile/layout';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import { allProjects } from '$lib/stores/allProjects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';

	let { children }: { children: Snippet } = $props();

	$effect(() => {
		phone.project.value = ALL;
		const view = phoneView(page.url.pathname);
		if (isProjectView(view) && showsAll(view) && !page.url.searchParams.has('task'))
			phone.rememberView(ALL, view);
	});

	// The subtasks in the rows come from these.
	$effect(() => {
		const ids = allProjects.list.map((p) => p.id);
		untrack(() => void tasks.loadAll(ids).catch(() => {}));
	});

	closeByGoingBack();
</script>

<AllProjects>{@render children()}</AllProjects>
<CaptureSheet all />
