<script lang="ts">
	/**
	 * A project: loads it into `currentProject` and renders the view only once it is there, so
	 * every view below can rely on `currentProject.project` being set. Also hosts the task
	 * panel, which opens on `?task=BEE-42` on any of these routes.
	 */
	import type { Snippet } from 'svelte';
	import { page } from '$app/state';
	import { Button, Drawer, EmptyState, ErrorState, Skeleton } from '$lib/components/ui';
	import TaskPanel from '$lib/features/task/TaskPanel.svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';

	let { children }: { children: Snippet } = $props();

	const key = $derived((page.params.key ?? '').toUpperCase());

	$effect(() => {
		void currentProject.load(key);
	});
	$effect(() => () => {
		// Between the desktop and the phone layout (which mounts this one, too) the project stays:
		// the next view already renders from it.
		if (!/^\/[pm]\/[^/]+\//.test(page.url.pathname)) currentProject.clear();
	});

	const project = $derived(currentProject.project);
	const ref = $derived(taskPanel.ref);
	// Keep the last ref while the drawer slides out.
	let shownRef = $state<string | null>(null);
	$effect(() => {
		if (ref) shownRef = ref;
	});
</script>

<svelte:head>
	<title>{project ? `${project.name} · BeeProject` : 'BeeProject'}</title>
</svelte:head>

{#if currentProject.notFound}
	<EmptyState title={t('project.notFound')} description={t('project.notFoundHint')}>
		<Button variant="primary" href="/">{t('project.backToProjects')}</Button>
	</EmptyState>
{:else if currentProject.error}
	<ErrorState error={currentProject.error} onretry={() => currentProject.load(key)} />
{:else if !project || project.key !== key}
	<div class="flex flex-col gap-4 px-4 pt-6 sm:px-6 lg:px-8" aria-busy="true">
		<Skeleton class="h-7 w-48" />
		<Skeleton class="h-4 w-72" />
		<div class="mt-4 grid gap-4 sm:grid-cols-3">
			<Skeleton class="h-40 w-full rounded-xl" />
			<Skeleton class="h-40 w-full rounded-xl" />
			<Skeleton class="h-40 w-full rounded-xl max-sm:hidden" />
		</div>
	</div>
{:else}
	{@render children()}
{/if}

<Drawer open={ref !== null} label={t('taskPanel.label')} onclose={() => taskPanel.close()}>
	{#if shownRef}
		<TaskPanel ref={shownRef} />
	{/if}
</Drawer>
