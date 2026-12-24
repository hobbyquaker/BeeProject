<script lang="ts">
	/** The project overview: the first thing one sees after signing in. */
	import { Archive, ChevronDown, Plus } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { api, type Project } from '$lib/api';
	import { Button, ErrorState, Skeleton, toast } from '$lib/components/ui';
	import { firstName, greeting, nextTarget } from '$lib/features/projects/logic';
	import { t } from '$lib/features/projects/messages';
	import { newProject } from '$lib/features/projects/new-project.svelte';
	import { overview } from '$lib/features/projects/overview.svelte';
	import ProjectCard from '$lib/features/projects/ProjectCard.svelte';
	import Welcome from '$lib/features/projects/Welcome.svelte';
	import { formatCountdown, t as core, today } from '$lib/i18n/index.svelte';
	import { live, onLiveReconnect } from '$lib/stores/live.svelte';
	import { projects } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';

	let showArchived = $state(false);
	let restoring = $state<number | null>(null);

	const openTasks = $derived(projects.list.reduce((sum, p) => sum + p.open_task_count, 0));
	const next = $derived(nextTarget(projects.list, today()));
	const summary = $derived(
		[
			t('summary.projects', { count: projects.list.length }),
			openTasks > 0 ? core('nav.openTasks', { count: openTasks }) : t('summary.nothingOpen')
		].join(', ')
	);

	onLiveReconnect(() => void overview.loadArchived());

	onMount(() => {
		void overview.loadArchived();
		// The list only refetches on project events; here the number of open tasks matters too.
		let timer: ReturnType<typeof setTimeout> | undefined;
		const recount = () => {
			clearTimeout(timer);
			timer = setTimeout(() => void projects.load(true), 400);
		};
		if (projects.loaded) recount();
		const off = [
			live.on('task.created', recount),
			live.on('task.updated', recount),
			live.on('task.deleted', recount),
			live.on('project.updated', () => void overview.loadArchived()),
			live.on('project.deleted', (e) => overview.dropArchived(e.project_id))
		];
		return () => {
			clearTimeout(timer);
			for (const f of off) f();
		};
	});

	async function restore(project: Project) {
		restoring = project.id;
		try {
			const p = await api.projects.update(project.id, { archived: false });
			overview.dropArchived(p.id);
			projects.upsert(p);
			toast.success(t('archived.restored', { name: p.name }));
		} catch (e) {
			toast.error(e);
		} finally {
			restoring = null;
		}
	}
</script>

<svelte:head><title>{core('nav.projects')} · BeeProject</title></svelte:head>

{#if projects.error && !projects.loaded}
	<ErrorState error={projects.error} onretry={() => projects.load(true)} />
{:else if projects.loaded && projects.list.length === 0}
	<Welcome />
{:else}
	<header
		class="mx-auto flex w-full max-w-7xl flex-wrap items-end justify-between gap-x-6 gap-y-4 px-4 pt-7 pb-6 sm:px-6 sm:pt-9 lg:px-8"
	>
		<div class="min-w-0">
			<h1 class="text-2xl leading-8 font-semibold tracking-tight text-fg">
				{t(greeting(new Date().getHours()), { name: firstName(session.user?.name ?? '') })}
			</h1>
			{#if projects.loaded}
				<p class="mt-1 text-sm text-muted tabular">
					{summary}{#if next}<span class="mx-2 text-subtle max-sm:hidden" aria-hidden="true">
							·
						</span><span class="max-sm:block">
							{t('summary.nextDay', {
								name: next.name,
								countdown: formatCountdown(next.target_date)
							})}
						</span>{/if}
				</p>
			{:else}
				<Skeleton class="mt-2 h-4 w-56" />
			{/if}
		</div>
		<Button variant="primary" icon={Plus} onclick={() => newProject.open()}>
			{core('nav.newProject')}
		</Button>
	</header>

	<div class="mx-auto w-full max-w-7xl px-4 sm:px-6 lg:px-8">
		{#if !projects.loaded}
			<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3" aria-busy="true">
				{#each [0, 1, 2] as i (i)}
					<Skeleton class="h-40 w-full rounded-xl" />
				{/each}
			</div>
		{:else}
			<ul class="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
				{#each projects.list as project (project.id)}
					<li><ProjectCard {project} /></li>
				{/each}
			</ul>
		{/if}
	</div>
{/if}

{#if projects.loaded && overview.archived.length > 0}
	<section class="mx-auto w-full max-w-7xl px-4 pt-8 pb-10 sm:px-6 lg:px-8">
		<Button
			variant="ghost"
			size="sm"
			icon={Archive}
			aria-expanded={showArchived}
			aria-controls="archived-projects"
			class="-ml-2.5"
			onclick={() => (showArchived = !showArchived)}
		>
			{showArchived ? t('archived.hide') : t('archived.show', { count: overview.archived.length })}
			<ChevronDown
				size={14}
				class="transition-transform duration-200 {showArchived ? 'rotate-180' : ''}"
				aria-hidden="true"
			/>
		</Button>
		<div id="archived-projects">
			{#if showArchived}
				<ul class="mt-3 grid animate-fade-in gap-4 sm:grid-cols-2 xl:grid-cols-3">
					{#each overview.archived as project (project.id)}
						<li>
							<ProjectCard
								{project}
								onrestore={project.role === 'owner' ? () => restore(project) : undefined}
								restoring={restoring === project.id}
							/>
						</li>
					{/each}
				</ul>
			{/if}
		</div>
	</section>
{:else}
	<div class="pb-10"></div>
{/if}
