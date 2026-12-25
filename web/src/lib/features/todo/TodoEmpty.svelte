<script lang="ts">
	/** Why there is nothing to do next, in a friendly way, and what to do about it. */
	import { Button, EmptyState } from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { isOver } from '$lib/features/decisions/need';
	import { ALL, projectHref } from '$lib/components/shell';
	import { inAllProjects } from '$lib/features/all/context';
	import { allProjects } from '$lib/stores/allProjects.svelte';
	import type { ProjectDetail } from '$lib/api';
	import { tasks } from '$lib/stores/tasks.svelte';
	import type { TodoFilter } from './logic';
	import { t } from './messages';

	interface Props {
		filter: TodoFilter;
		/** The project the list is about, or several of them. */
		projects: readonly ProjectDetail[];
		/** Tasks are listed as waiting below. */
		waiting: boolean;
		/** Open decisions they wait for are listed above. */
		deciding?: boolean;
		/** Tasks wait for somebody booked or for a quote, listed below too. */
		provider: boolean;
		onshowall: () => void;
	}
	let { filter, projects, waiting, deciding = false, provider, onshowall }: Props = $props();

	const all = inAllProjects();
	// The list does not say whether everything is done or only parked; the project's tasks do.
	let known = $state(false);
	$effect(() => {
		const ids = projects.map((p) => p.id);
		if (filter !== 'all' || waiting || provider) return;
		tasks.loadAll(ids).then(
			() => (known = true),
			() => (known = true)
		);
	});
	const tops = $derived(
		projects.flatMap((p) => tasks.inProject(p.id).filter((x) => x.parent_id === null))
	);
	const parked = $derived(tops.filter((x) => !isOver(x)).length);
	const name = $derived(allProjects.peopleOf(projects).find((u) => u.id === filter)?.name ?? '');
	const board = $derived(projectHref(all ? ALL : (projects[0]?.key ?? ''), 'board'));
</script>

{#snippet toBoard()}
	<Button href={board}>{t('empty.toBoard')}</Button>
{/snippet}

{#if filter !== 'all'}
	{const kind = $derived(typeof filter === 'number' ? 'person' : filter)}
	<EmptyState
		title={t(`empty.${kind}.title`, { name })}
		description={t(`empty.${kind}.text`, { name })}
	>
		<Button onclick={onshowall}>{t('empty.showAll')}</Button>
	</EmptyState>
{:else if provider}
	<EmptyState title={t('empty.provider.title')} description={t('empty.provider.text')}>
		{@render toBoard()}
	</EmptyState>
{:else if waiting}
	{const kind = $derived(deciding ? 'deciding' : 'waiting')}
	<EmptyState title={t(`empty.${kind}.title`)} description={t(`empty.${kind}.text`)}>
		{@render toBoard()}
	</EmptyState>
{:else if known}
	{#if parked > 0}
		<EmptyState
			title={t('empty.ideas.title')}
			description={t('empty.ideas.text', { count: parked })}
		>
			<Button variant="primary" href={board}>{t('empty.toBoard')}</Button>
		</EmptyState>
	{:else if tops.length > 0}
		<EmptyState title={t('empty.done.title')} description={t('empty.done.text')}>
			{@render toBoard()}
		</EmptyState>
	{:else}
		<EmptyState title={t('empty.new.title')} description={t('empty.new.text')}>
			<Button variant="primary" href={board}>{t('empty.toBoard')}</Button>
			<AskButton
				size="md"
				variant="secondary"
				label={assistantMessages('ask.plan')}
				question={assistantMessages('ask.planPrompt')}
			/>
		</EmptyState>
	{/if}
{/if}
