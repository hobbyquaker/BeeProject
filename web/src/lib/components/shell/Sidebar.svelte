<script lang="ts">
	/**
	 * The sidebar: the bee, the open project's views in two groups (work, plan) with its
	 * settings apart (or the views that show all projects at once), and the list of projects.
	 * `collapsed` reduces it to an icon rail.
	 */
	import { BookOpen, House, PanelLeftClose, PanelLeftOpen, Plus } from '@lucide/svelte';
	import { page } from '$app/state';
	import {
		AllProjectsTile,
		IconButton,
		Logo,
		ProjectTile,
		Skeleton,
		Tooltip
	} from '$lib/components/ui';
	import { t } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import {
		ALL,
		isAllProjects,
		projectHref,
		projectKeyIn,
		projectNav,
		settingsItem,
		showsAll,
		viewFromPath,
		type NavItem
	} from './nav';

	interface Props {
		collapsed?: boolean;
		/** There is no room for more right now: no button to expand it. */
		fixed?: boolean;
		/** Inside the off-canvas drawer on narrow screens: no collapse button. */
		mobile?: boolean;
		/** Called after a link was followed (the drawer closes itself). */
		onnavigate?: () => void;
	}
	let { collapsed = false, fixed = false, mobile = false, onnavigate }: Props = $props();

	/** The address decides, not what is loaded: outside a project there is none (B-24). */
	const key = $derived(projectKeyIn(page.url.pathname));
	const project = $derived(
		key === null
			? undefined
			: currentProject.project?.key === key
				? currentProject.project
				: projects.byKey(key)
	);
	const all = $derived(isAllProjects(page.url.pathname));
	/** With a single project there is nothing to put together. */
	const offersAll = $derived(all || projects.list.length > 1);
	const openEverywhere = $derived(projects.list.reduce((n, p) => n + p.open_task_count, 0));
	const view = $derived(viewFromPath(page.url.pathname));
	const atHome = $derived(page.url.pathname === '/');
	const inWiki = $derived(/^\/wiki(\/|$)/.test(page.url.pathname));

	/** From one of these views to the same of all projects, and back from there to that of one. */
	const allHref = $derived(projectHref(ALL, showsAll(view) ? view : 'board'));
	const hrefOf = (projectKey: string) => projectHref(projectKey, all && view ? view : 'board');

	const row =
		'group relative flex items-center gap-2.5 rounded-lg text-sm transition-colors duration-100 touch:min-h-11 ';
	function rowClass(active: boolean): string {
		return (
			row +
			(collapsed ? 'size-9 justify-center ' : 'h-8 px-2 ') +
			(active
				? 'bg-accent-soft text-fg font-semibold'
				: 'text-muted hover:bg-hover hover:text-fg font-medium')
		);
	}
</script>

{#snippet navLink(item: NavItem, projectKey: string)}
	{const active = $derived(view === item.view)}
	<li>
		<Tooltip text={t(item.label)} shortcut={item.shortcut} side="right" disabled={!collapsed}>
			<a
				href={projectHref(projectKey, item.view)}
				class={rowClass(active)}
				aria-current={active ? 'page' : undefined}
				aria-label={collapsed ? t(item.label) : undefined}
				onclick={onnavigate}
			>
				<item.icon
					size={17}
					strokeWidth={active ? 2.1 : 1.8}
					class="shrink-0 {active ? 'text-accent-text' : ''}"
					aria-hidden="true"
				/>
				{#if !collapsed}<span class="truncate">{t(item.label)}</span>{/if}
			</a>
		</Tooltip>
	</li>
{/snippet}

<div class="flex h-full min-h-0 flex-col">
	<!-- Brand -->
	<div
		class="flex h-14 shrink-0 items-center {collapsed
			? 'justify-center'
			: 'justify-between pr-2 pl-4'}"
	>
		<a
			href="/"
			class="flex items-center rounded-lg"
			aria-label={t('nav.overview')}
			onclick={onnavigate}
		>
			{#if collapsed}
				<Logo size={34} />
			{:else}
				<Logo variant="wordmark" size={38} />
			{/if}
		</a>
		{#if !collapsed && !mobile}
			<IconButton
				icon={PanelLeftClose}
				label={t('nav.collapse')}
				size="sm"
				onclick={() => (ui.sidebarCollapsed = true)}
			/>
		{/if}
	</div>

	<nav
		class="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto pt-2 pb-4 {collapsed
			? 'items-center px-0'
			: 'px-3'}"
		aria-label={t('nav.main')}
	>
		<!-- All projects at once, or the open one -->
		{#if all}
			<section
				class="flex flex-col gap-3 {collapsed ? 'items-center' : ''}"
				aria-label={t('nav.allProjects')}
			>
				{#if collapsed}
					<Tooltip text={t('nav.allProjects')} side="right">
						<span><AllProjectsTile projects={projects.list} /></span>
					</Tooltip>
				{:else}
					<div class="flex items-center gap-2.5 px-2">
						<AllProjectsTile projects={projects.list} />
						<div class="min-w-0">
							<p class="truncate text-sm leading-5 font-semibold text-fg">{t('nav.allProjects')}</p>
							<p class="truncate text-xs leading-4 text-subtle tabular">
								{t('nav.openTasks', { count: openEverywhere })}
							</p>
						</div>
					</div>
				{/if}
				<ul class="flex flex-col gap-0.5">
					{#each projectNav
						.flatMap((g) => g.items)
						.filter((i) => showsAll(i.view)) as item (item.view)}
						{@render navLink(item, ALL)}
					{/each}
				</ul>
			</section>
			<div class="border-line {collapsed ? 'w-8' : 'mx-2'} border-t"></div>
		{:else if key}
			<section
				class="flex flex-col gap-3 {collapsed ? 'items-center' : ''}"
				aria-label={t('nav.project')}
			>
				{#if project}
					{#if collapsed}
						<Tooltip text={project.name} side="right">
							<a href={projectHref(project.key)} aria-label={project.name} onclick={onnavigate}>
								<ProjectTile {project} />
							</a>
						</Tooltip>
					{:else}
						<div class="flex items-center gap-2.5 px-2">
							<ProjectTile {project} />
							<div class="min-w-0">
								<p class="truncate text-sm leading-5 font-semibold text-fg">{project.name}</p>
								<p class="truncate text-xs leading-4 text-subtle tabular">
									{project.key} · {t('nav.openTasks', { count: project.open_task_count })}
								</p>
							</div>
						</div>
					{/if}
				{:else if !collapsed}
					<div class="flex items-center gap-2.5 px-2">
						<Skeleton class="size-8 rounded-lg" />
						<div class="flex flex-1 flex-col gap-1.5">
							<Skeleton class="h-3.5 w-28" />
							<Skeleton class="h-3 w-16" />
						</div>
					</div>
				{/if}

				{#each projectNav as group (group.id)}
					<div class={collapsed ? 'border-t border-line pt-3 first:border-0' : ''}>
						{#if !collapsed}
							<h3
								class="px-2 pb-1 text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase"
							>
								{t(group.label)}
							</h3>
						{/if}
						<ul class="flex flex-col gap-0.5">
							{#each group.items as item (item.view)}
								{@render navLink(item, key)}
							{/each}
						</ul>
					</div>
				{/each}
				<ul class={collapsed ? 'border-t border-line pt-3' : ''}>
					{@render navLink(settingsItem, key)}
				</ul>
			</section>
			<div class="border-line {collapsed ? 'w-8' : 'mx-2'} border-t"></div>
		{/if}

		<!-- One wiki for everything, so it stands outside the projects -->
		<ul>
			<li>
				<Tooltip text={t('nav.wiki')} shortcut="G W" side="right" disabled={!collapsed}>
					<a
						href="/wiki"
						class={rowClass(inWiki)}
						aria-current={inWiki ? 'page' : undefined}
						aria-label={collapsed ? t('nav.wiki') : undefined}
						onclick={onnavigate}
					>
						<BookOpen
							size={17}
							strokeWidth={inWiki ? 2.1 : 1.8}
							class="shrink-0 {inWiki ? 'text-accent-text' : ''}"
							aria-hidden="true"
						/>
						{#if !collapsed}<span class="truncate">{t('nav.wiki')}</span>{/if}
					</a>
				</Tooltip>
			</li>
		</ul>

		<!-- The projects -->
		<section class="flex flex-col {collapsed ? 'items-center' : ''}">
			{#if !collapsed}
				<div class="flex h-7 items-center justify-between pr-0.5 pl-2">
					<h3 class="text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase">
						{t('nav.projects')}
					</h3>
					<IconButton
						icon={Plus}
						label={t('nav.newProject')}
						size="sm"
						tooltipSide="right"
						onclick={() => {
							ui.newProjectOpen = true;
							onnavigate?.();
						}}
					/>
				</div>
			{/if}
			<ul class="flex flex-col gap-0.5">
				<li>
					<Tooltip text={t('nav.overview')} side="right" disabled={!collapsed}>
						<a
							href="/"
							class={rowClass(atHome)}
							aria-current={atHome ? 'page' : undefined}
							aria-label={collapsed ? t('nav.overview') : undefined}
							onclick={onnavigate}
						>
							<House
								size={17}
								strokeWidth={atHome ? 2.1 : 1.8}
								class="shrink-0 {atHome ? 'text-accent-text' : ''}"
								aria-hidden="true"
							/>
							{#if !collapsed}<span class="truncate">{t('nav.overview')}</span>{/if}
						</a>
					</Tooltip>
				</li>
				{#if offersAll}
					<li>
						<Tooltip text={t('nav.allProjects')} side="right" disabled={!collapsed}>
							<a
								href={allHref}
								class="{rowClass(false)} {all ? '!text-fg' : ''}"
								aria-label={collapsed ? t('nav.allProjects') : undefined}
								onclick={onnavigate}
							>
								<AllProjectsTile
									projects={projects.list}
									size="sm"
									class={collapsed ? '' : '-ml-0.5'}
								/>
								{#if !collapsed}
									<span class="min-w-0 flex-1 truncate">{t('nav.allProjects')}</span>
								{/if}
							</a>
						</Tooltip>
					</li>
				{/if}
				{#if !projects.loaded && projects.error}
					<!-- the page shows the error; nothing to list -->
				{:else if !projects.loaded}
					{#if !collapsed}
						{#each [0, 1, 2] as i (i)}
							<li class="flex h-8 items-center gap-2.5 px-2">
								<Skeleton class="size-5 rounded-md" />
								<Skeleton class="h-3.5 {i === 1 ? 'w-20' : 'w-32'}" />
							</li>
						{/each}
					{/if}
				{:else}
					{#each projects.list as p (p.id)}
						{const active = $derived(p.key === key)}
						<li>
							<Tooltip text={p.name} side="right" disabled={!collapsed}>
								<a
									href={hrefOf(p.key)}
									class="{rowClass(false)} {active ? '!text-fg' : ''}"
									aria-label={collapsed ? p.name : undefined}
									onclick={onnavigate}
								>
									<ProjectTile project={p} size="sm" class={collapsed ? '' : '-ml-0.5'} />
									{#if !collapsed}
										<span class="min-w-0 flex-1 truncate">{p.name}</span>
										{#if p.open_task_count > 0}
											<span class="text-xs font-normal text-subtle tabular">
												{p.open_task_count}
											</span>
										{/if}
									{/if}
								</a>
							</Tooltip>
						</li>
					{:else}
						{#if !collapsed}
							<li class="px-2 py-1.5 text-[0.8125rem] text-subtle">{t('nav.noProjects')}</li>
						{/if}
					{/each}
				{/if}
			</ul>
			{#if collapsed}
				<IconButton
					icon={Plus}
					label={t('nav.newProject')}
					tooltipSide="right"
					class="mt-1"
					onclick={() => (ui.newProjectOpen = true)}
				/>
			{/if}
		</section>
	</nav>

	{#if collapsed && !mobile && !fixed}
		<div class="flex shrink-0 justify-center pb-3">
			<IconButton
				icon={PanelLeftOpen}
				label={t('nav.expand')}
				tooltipSide="right"
				onclick={() => (ui.sidebarCollapsed = false)}
			/>
		</div>
	{/if}
</div>
