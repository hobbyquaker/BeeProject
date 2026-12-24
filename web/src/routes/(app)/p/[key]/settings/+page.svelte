<script lang="ts">
	/** Project settings; the open section is in the URL (`?section=columns`). */
	import { Columns3, SlidersHorizontal, Tag, Users } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { confirm, PageHeader, TabPanel, Tabs, type TabItem } from '$lib/components/ui';
	import { t } from '$lib/features/projects/messages';
	import { GeneralForm } from '$lib/features/projects/settings/general-form.svelte';
	import GeneralSettings from '$lib/features/projects/settings/GeneralSettings.svelte';
	import LabelSettings from '$lib/features/projects/settings/LabelSettings.svelte';
	import MemberSettings from '$lib/features/projects/settings/MemberSettings.svelte';
	import StatusSettings from '$lib/features/projects/settings/StatusSettings.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';

	type Section = 'general' | 'columns' | 'labels' | 'members';
	const sections: readonly Section[] = ['general', 'columns', 'labels', 'members'];

	const project = $derived(currentProject.project);
	const section = $derived.by((): Section => {
		const s = page.url.searchParams.get('section') as Section | null;
		return s && sections.includes(s) ? s : 'general';
	});
	const tabs = $derived<TabItem<Section>[]>([
		{ value: 'general', label: t('tab.general'), icon: SlidersHorizontal },
		{
			value: 'columns',
			label: t('tab.columns'),
			icon: Columns3,
			count: project?.statuses.length
		},
		{ value: 'labels', label: t('tab.labels'), icon: Tag, count: project?.labels.length },
		{ value: 'members', label: t('tab.members'), icon: Users, count: project?.members.length }
	]);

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

	function show(next: Section) {
		const url = new URL(page.url.href);
		if (next === 'general') url.searchParams.delete('section');
		else url.searchParams.set('section', next);
		void goto(url.pathname + url.search, { reset: false, replace: true });
	}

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
			void goto(to.pathname + to.search);
		});
	});
</script>

<svelte:head>
	<title>{t('settings.title')} · {project?.name ?? ''} · BeeProject</title>
</svelte:head>

{#if project}
	<div class="mx-auto w-full max-w-4xl pb-16">
		<PageHeader title={t('settings.title')} class="pb-2" />
		<Tabs
			bind:value={() => section, show}
			{tabs}
			label={t('tab.label')}
			class="px-4 sm:px-6 lg:px-8"
			listClass="max-sm:-mx-4 max-sm:px-4"
		>
			<TabPanel value={section} class="pt-6">
				<!-- Stays mounted: an upload in the description goes on while one looks at another section. -->
				<div hidden={section !== 'general'}><GeneralSettings {project} {form} /></div>
				{#if section === 'columns'}
					<StatusSettings {project} />
				{:else if section === 'labels'}
					<LabelSettings {project} />
				{:else if section === 'members'}
					<MemberSettings {project} onleave={() => (leaving = true)} />
				{/if}
			</TabPanel>
		</Tabs>
	</div>
{/if}
