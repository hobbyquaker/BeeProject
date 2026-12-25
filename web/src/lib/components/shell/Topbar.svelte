<script lang="ts">
	/**
	 * The top bar: where you are (project and view), the search field that opens the command
	 * palette, the notification bell and the account menu.
	 */
	import { Menu as MenuIcon, Search } from '@lucide/svelte';
	import { page } from '$app/state';
	import { AllProjectsTile, Countdown, IconButton, Kbd, ProjectTile } from '$lib/components/ui';
	import { AssistantToggle } from '$lib/features/assistant';
	import ToPhoneView from '$lib/features/mobile/ToPhoneView.svelte';
	import NotificationBell from '$lib/features/notifications/NotificationBell.svelte';
	import { ProjectWatch } from '$lib/features/watch';
	import { t } from '$lib/i18n/index.svelte';
	import { currentProject, projects } from '$lib/stores/projects.svelte';
	import { ui } from '$lib/stores/ui.svelte';
	import { allProjectViews, isAllProjects, projectKeyIn, viewFromPath } from './nav';
	import UserMenu from './UserMenu.svelte';

	/** The wiki, one's own settings and the administration belong to no project. */
	const project = $derived(projectKeyIn(page.url.pathname) ? currentProject.project : null);
	const all = $derived(isAllProjects(page.url.pathname));
	const view = $derived(viewFromPath(page.url.pathname));
	const viewItem = $derived(allProjectViews.find((i) => i.view === view));
</script>

<header
	class="@container/top sticky top-0 z-30 shrink-0 border-b border-line bg-canvas/85 pt-safe backdrop-blur-md"
>
	<div class="flex h-14 items-center gap-2 pr-3 pl-2 sm:pr-4 lg:pl-6">
		<IconButton
			icon={MenuIcon}
			label={t('nav.openMenu')}
			class="lg:hidden"
			tooltip={false}
			onclick={() => (ui.mobileNavOpen = true)}
		/>

		<div class="flex min-w-0 flex-1 items-center gap-2.5">
			{#if all}
				<AllProjectsTile projects={projects.list} size="sm" class="lg:hidden" />
				<div class="flex min-w-0 items-baseline gap-2">
					<span class="truncate text-sm font-semibold text-fg">{t('nav.allProjects')}</span>
					{#if viewItem}
						<span class="text-subtle max-sm:hidden" aria-hidden="true">/</span>
						<span class="truncate text-sm text-muted max-sm:hidden">{t(viewItem.label)}</span>
					{/if}
				</div>
			{:else if project}
				<ProjectTile {project} size="sm" class="lg:hidden" />
				<div class="flex min-w-0 items-baseline gap-2">
					<span class="truncate text-sm font-semibold text-fg">{project.name}</span>
					{#if viewItem}
						<span class="text-subtle max-sm:hidden" aria-hidden="true">/</span>
						<span class="truncate text-sm text-muted max-sm:hidden">{t(viewItem.label)}</span>
					{/if}
				</div>
				{#if project.target_date}
					<Countdown date={project.target_date} class="max-sm:hidden" />
				{/if}
				{#if !project.archived}<ProjectWatch {project} />{/if}
			{/if}
		</div>

		<button
			type="button"
			class="hidden h-9 w-64 items-center gap-2 rounded-lg border border-line bg-surface pr-2 pl-3 text-sm text-subtle shadow-xs transition-colors hover:border-line-strong hover:text-muted @2xl/top:flex"
			onclick={() => (ui.paletteOpen = true)}
			aria-keyshortcuts="Control+K Meta+K"
		>
			<Search size={15} aria-hidden="true" />
			<span class="flex-1 truncate text-left">{t('topbar.search')}</span>
			<Kbd keys="Mod K" />
		</button>
		<IconButton
			icon={Search}
			label={t('topbar.searchShort')}
			class="@2xl/top:hidden"
			onclick={() => (ui.paletteOpen = true)}
		/>
		<ToPhoneView />
		<AssistantToggle />
		<NotificationBell />
		<UserMenu />
	</div>
</header>
