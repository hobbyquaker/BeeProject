<script lang="ts">
	/**
	 * The frame of the views over all projects (`/all/…`, on the phone `/m/all/…`): loads the projects with
	 * their columns, and hosts the task panel. The panel's sections read `currentProject`, so opening a
	 * task here opens its project behind the panel; the view itself never looks at it.
	 */
	import { untrack, type Snippet } from 'svelte';
	import { Button, Drawer, EmptyState, ErrorState, Skeleton } from '$lib/components/ui';
	import TaskPanel from '$lib/features/task/TaskPanel.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { allProjects } from '$lib/stores/allProjects.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { parseTaskRef } from '$lib/utils/project';
	import { provideAllProjects } from './context';
	import { t } from './messages';

	let { children }: { children: Snippet } = $props();
	provideAllProjects();

	$effect(() => void allProjects.load());

	const ref = $derived(taskPanel.ref);
	const key = $derived(ref ? parseTaskRef(ref)?.key : undefined);
	$effect(() => {
		if (key && currentProject.key !== key) untrack(() => void currentProject.load(key));
	});
	// Keep the last ref while the drawer slides out.
	let shownRef = $state<string | null>(null);
	$effect(() => {
		if (ref) shownRef = ref;
	});
</script>

<svelte:head><title>{core('nav.allProjects')} · BeeProject</title></svelte:head>

{#if allProjects.error}
	<ErrorState error={allProjects.error} onretry={() => allProjects.load(true)} />
{:else if !allProjects.loaded}
	<div class="flex flex-col gap-4 px-4 pt-6 sm:px-6 lg:px-8" aria-busy="true">
		<Skeleton class="h-7 w-48" />
		<Skeleton class="h-8 w-80 max-w-full rounded-full" />
		<div class="mt-4 grid gap-4 sm:grid-cols-3">
			<Skeleton class="h-40 w-full rounded-xl" />
			<Skeleton class="h-40 w-full rounded-xl" />
			<Skeleton class="h-40 w-full rounded-xl max-sm:hidden" />
		</div>
	</div>
{:else if projects.list.length === 0}
	<EmptyState title={t('empty.title')} description={t('empty.body')}>
		<Button variant="primary" href="/">{t('empty.toProjects')}</Button>
	</EmptyState>
{:else}
	{@render children()}
{/if}

<Drawer open={ref !== null} label={core('taskPanel.label')} onclose={() => taskPanel.close()}>
	{#if shownRef}
		<TaskPanel ref={shownRef} />
	{/if}
</Drawer>
