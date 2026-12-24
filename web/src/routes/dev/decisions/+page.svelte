<script lang="ts">
	/**
	 * <TaskDecisions> on its own, as wide as in the task panel, against a real backend or the mock.
	 * Sign in first, then open /dev/decisions?task=BAD-3.
	 */
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api, type Task } from '$lib/api';
	import { TaskDecisions } from '$lib/features/decisions';
	import { currentProject, live, projects, session } from '$lib/stores';
	import { errorMessage } from '$lib/utils/errors';

	const ref = page.url.searchParams.get('task') ?? 'BAD-1';
	let task = $state<Task | null>(null);
	let error = $state<unknown>(null);

	onMount(() => {
		void (async () => {
			try {
				await session.load(true);
				await projects.load();
				await currentProject.load(ref.split('-')[0]);
				task = await api.tasks.byRef(ref);
				live.start();
			} catch (e) {
				error = e;
			}
		})();
		return () => live.stop();
	});
</script>

<svelte:head><title>Decisions · BeeProject</title></svelte:head>

<div
	class="mx-auto min-h-dvh w-full max-w-[46rem] border-x border-line bg-surface px-4 py-6 sm:px-6"
>
	{#if error}
		<p class="text-sm text-danger-text">{errorMessage(error)}</p>
	{:else if task}
		<h1 class="mb-6 text-xl font-semibold tracking-tight text-fg">{task.title}</h1>
		<TaskDecisions taskId={task.id} />
	{/if}
</div>
