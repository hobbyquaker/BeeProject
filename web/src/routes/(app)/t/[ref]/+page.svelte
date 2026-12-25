<script lang="ts">
	/** `/t/BAD-12`: a task on its own page, for links from anywhere and for more room. */
	import { untrack } from 'svelte';
	import { page } from '$app/state';
	import { ErrorState } from '$lib/components/ui';
	import TaskPanel from '$lib/features/task/TaskPanel.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { parseTaskRef } from '$lib/utils/project';

	const ref = $derived((page.params.ref ?? '').toUpperCase());
	const key = $derived(parseTaskRef(ref)?.key);

	$effect(() => {
		if (key && currentProject.key !== key) untrack(() => void currentProject.load(key));
	});
	const shown = $derived(tasks.byRef(ref));
</script>

<svelte:head>
	<title>{ref} {shown ? titleOf(shown) : ''} · BeeProject</title>
</svelte:head>

{#if currentProject.error}
	<ErrorState error={currentProject.error} onretry={() => key && currentProject.load(key)} />
{:else}
	<TaskPanel {ref} mode="page" />
{/if}
