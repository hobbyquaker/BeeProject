<script lang="ts">
	/** Which project one is in, and the sheet to go to another, in the view it was left in. */
	import { Check, ChevronDown, LayoutGrid, Plus, Search } from '@lucide/svelte';
	import { page } from '$app/state';
	import { ALL, isAllProjects, projectKeyIn } from '$lib/components/shell';
	import {
		AllProjectsTile,
		Button,
		Countdown,
		Dialog,
		IconButton,
		Logo,
		ProjectTile,
		Skeleton
	} from '$lib/components/ui';
	import { newProject } from '$lib/features/projects/new-project.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { isProjectView, phoneView } from './layout';
	import { t } from './messages';
	import { phone } from './phone.svelte';

	const all = $derived(isAllProjects(page.url.pathname));
	const key = $derived(projectKeyIn(page.url.pathname));
	const project = $derived(currentProject.project?.key === key ? currentProject.project : null);
	/** Already known from the list while its details load. */
	const shown = $derived(project ?? (key ? projects.byKey(key) : undefined));
	/** Under "More" one stays there: the notifications, the settings of the other project. */
	const view = $derived(phoneView(page.url.pathname));
	const hrefOf = (key: string) => {
		const stay = view && !isProjectView(view) && !(key === ALL && view === 'settings');
		return `/m/${key}/${stay ? view : phone.lastView(key)}`;
	};
	const openEverywhere = $derived(projects.list.reduce((n, p) => n + p.open_task_count, 0));
	const tile = $derived(phone.lying ? 'sm' : 'md');
	let open = $state(false);
</script>

<div
	class="bee-top flex h-14 min-w-0 items-center gap-2 pr-3 pl-2 lying:h-8 lying:max-w-1/2 lying:gap-0 lying:pr-0 lying:pl-1"
>
	{#if shown || projects.list.length > 0}
		<button
			type="button"
			class="flex h-12 min-w-0 items-center gap-2.5 rounded-lg px-2 text-left transition-colors active:bg-hover lying:h-8 lying:gap-2"
			aria-haspopup="dialog"
			aria-label={t('project.switch', {
				name: all ? core('nav.allProjects') : (shown?.name ?? '–')
			})}
			onclick={() => (open = true)}
		>
			{#if all}
				<AllProjectsTile projects={projects.list} size={tile} />
				<span
					class="truncate text-base leading-5 font-semibold tracking-tight text-fg lying:text-sm"
				>
					{core('nav.allProjects')}
				</span>
			{:else if shown}
				<ProjectTile project={shown} size={tile} />
				<span class="min-w-0">
					<span
						class="block truncate text-base leading-5 font-semibold tracking-tight text-fg lying:text-sm lying:leading-4"
					>
						{shown.name}
					</span>
					{#if shown.target_date}
						<Countdown
							date={shown.target_date}
							variant="text"
							class="block truncate text-xs leading-4 text-muted lying:text-2xs lying:leading-3.5"
						/>
					{/if}
				</span>
			{:else if key}
				<Skeleton class="size-8 rounded-lg" /><Skeleton class="h-4 w-32" />
			{:else}
				<Logo size={30} />
				<span class="text-[1.0625rem] font-semibold tracking-tight text-fg">
					{core('nav.projects')}
				</span>
			{/if}
			<ChevronDown size={18} class="shrink-0 text-subtle" aria-hidden="true" />
		</button>
	{:else}
		<span class="flex items-center gap-2.5 px-2"><Logo size={30} variant="wordmark" /></span>
	{/if}
	<span class="flex-1"></span>
	<!-- The command palette (task 15) finds tasks, pages and places. -->
	<IconButton
		icon={Search}
		label={core('common.search')}
		tooltip={false}
		class="lying:h-8 lying:w-11"
		onclick={() => (ui.paletteOpen = true)}
	/>
</div>

<Dialog bind:open title={t('project.title')} size="sm">
	<ul class="-mx-2 flex flex-col gap-0.5">
		{#if all || projects.list.length > 1}
			<li>
				<a
					href={hrefOf(ALL)}
					aria-current={all ? 'true' : undefined}
					onclick={() => (open = false)}
					class="flex min-h-15 items-center gap-3.5 rounded-xl px-2.5 py-2 transition-colors active:bg-hover {all
						? 'bg-accent-soft'
						: ''}"
				>
					<AllProjectsTile projects={projects.list} size="lg" />
					<span class="min-w-0 flex-1">
						<span class="block text-base leading-snug font-medium text-fg">
							{core('nav.allProjects')}
						</span>
						<span class="text-[0.8125rem] text-muted">
							{core('nav.openTasks', { count: openEverywhere })}
						</span>
					</span>
					{#if all}<Check size={20} class="shrink-0 text-accent-text" aria-hidden="true" />{/if}
				</a>
			</li>
		{/if}
		{#each projects.list as p (p.id)}
			{const here = $derived(!all && p.key === shown?.key)}
			<li>
				<a
					href={hrefOf(p.key)}
					aria-current={here ? 'true' : undefined}
					onclick={() => (open = false)}
					class="flex min-h-15 items-center gap-3.5 rounded-xl px-2.5 py-2 transition-colors active:bg-hover {here
						? 'bg-accent-soft'
						: ''}"
				>
					<ProjectTile project={p} size="lg" />
					<span class="min-w-0 flex-1">
						<span class="line-clamp-2 text-base leading-snug font-medium text-fg">{p.name}</span>
						<span class="text-[0.8125rem] text-muted">
							{core('nav.openTasks', { count: p.open_task_count })}
						</span>
					</span>
					{#if here}<Check size={20} class="shrink-0 text-accent-text" aria-hidden="true" />{/if}
				</a>
			</li>
		{/each}
	</ul>
	<div class="mt-4 grid grid-cols-1 gap-2">
		<Button
			icon={Plus}
			onclick={() => {
				open = false;
				newProject.open();
			}}
		>
			{core('nav.newProject')}
		</Button>
		<Button variant="ghost" icon={LayoutGrid} href="/m/projects" onclick={() => (open = false)}>
			{t('project.all')}
		</Button>
	</div>
</Dialog>
