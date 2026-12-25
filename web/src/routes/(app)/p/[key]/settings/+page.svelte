<script lang="ts">
	/** Project settings; the open section is in the URL (`#columns`, in older links `?section=columns`). */
	import { Columns3, SlidersHorizontal, Tag, Trash2, Users, UsersRound } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { sectionOf } from '$lib/components/settings/sections';
	import SettingsLayout from '$lib/components/settings/SettingsLayout.svelte';
	import { confirm } from '$lib/components/ui';
	import { t } from '$lib/features/projects/messages';
	import { GeneralForm } from '$lib/features/projects/settings/general-form.svelte';
	import GeneralSettings from '$lib/features/projects/settings/GeneralSettings.svelte';
	import LabelSettings from '$lib/features/projects/settings/LabelSettings.svelte';
	import MemberSettings from '$lib/features/projects/settings/MemberSettings.svelte';
	import StatusSettings from '$lib/features/projects/settings/StatusSettings.svelte';
	import TrashSettings from '$lib/features/projects/settings/TrashSettings.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';

	const project = $derived(currentProject.project);
	const sections = $derived([
		{ id: 'general', label: t('tab.general'), icon: SlidersHorizontal },
		{
			id: 'columns',
			label: t('tab.columns'),
			icon: Columns3,
			count: project?.statuses.length
		},
		{ id: 'labels', label: t('tab.labels'), icon: Tag, count: project?.labels.length },
		{ id: 'members', label: t('tab.members'), icon: Users, count: project?.members.length },
		...(project && project.role !== 'viewer'
			? [{ id: 'trash', label: t('tab.trash'), icon: Trash2 } as const]
			: [])
	] as const);
	const section = $derived(
		sectionOf(
			page.url,
			sections.map((s) => s.id)
		)
	);
	let saves = $state(0);

	// The project layout renders this page only with a loaded project.
	const form = new GeneralForm(untrack(() => currentProject.project!));
	$effect(() => {
		const p = currentProject.project;
		if (p) untrack(() => form.sync(p));
	});

	// The number of tasks per column and label.
	$effect(() => {
		const id = project?.id;
		if (id) untrack(() => tasks.loadProject(id)).catch(() => {});
	});

	let leaving = false;
	beforeNavigate((nav) => {
		if (leaving || !form.dirty) return;
		const to = nav.to?.url;
		// Another section, the task panel, or the way to the sign-in: nothing gets lost by choice.
		if (to && (to.pathname === page.url.pathname || to.pathname === '/login')) return;
		nav.cancel();
		if (nav.willUnload || !to) return; // the browser asks
		void confirm({
			title: t('leave.title'),
			body: t('leave.body'),
			confirmLabel: t('leave.confirm'),
			danger: true
		}).then((ok) => {
			if (!ok) return;
			leaving = true;
			void goto(to.pathname + to.search + to.hash);
		});
	});
</script>

<svelte:head>
	<title>{t('settings.title')} · {project?.name ?? ''} · BeeProject</title>
</svelte:head>

{#if project}
	<SettingsLayout
		title={t('settings.title')}
		scope={t('settings.scope', { name: project.name })}
		scopeIcon={UsersRound}
		{sections}
		{section}
		{saves}
	>
		<!-- Stays mounted: an upload in the description goes on while one looks at another section. -->
		<div hidden={section !== 'general'}>
			<GeneralSettings {project} {form} onsaved={() => saves++} />
		</div>
		{#if section === 'columns'}
			<StatusSettings {project} />
		{:else if section === 'labels'}
			<LabelSettings {project} />
		{:else if section === 'members'}
			<MemberSettings {project} onleave={() => (leaving = true)} />
		{:else if section === 'trash'}
			<TrashSettings {project} />
		{/if}
	</SettingsLayout>
{/if}
