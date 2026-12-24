<script lang="ts">
	/** Why there is nothing to do next, in a friendly way, and what to do about it. */
	import { Button, EmptyState } from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { projectHref } from '$lib/components/shell';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import type { TodoFilter } from './logic';
	import { t } from './messages';

	interface Props {
		filter: TodoFilter;
		/** Tasks are listed as waiting below. */
		waiting: boolean;
		/** Tasks wait for somebody booked or for a quote, listed below too. */
		provider: boolean;
		onshowall: () => void;
	}
	let { filter, waiting, provider, onshowall }: Props = $props();

	const project = $derived(currentProject.project!);
	// The list does not say whether everything is done or only parked; the project's tasks do.
	let known = $state(false);
	$effect(() => {
		const id = project.id;
		if (filter !== 'all' || waiting || provider) return;
		tasks.loadProject(id).then(
			() => (known = true),
			() => (known = true)
		);
	});
	const all = $derived(tasks.inProject(project.id).filter((x) => x.parent_id === null));
	const parked = $derived(all.filter((x) => x.status_category !== 'done').length);
	const name = $derived(currentProject.users.find((u) => u.id === filter)?.name ?? '');
	const board = $derived(projectHref(project.key, 'board'));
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
	<EmptyState title={t('empty.waiting.title')} description={t('empty.waiting.text')}>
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
	{:else if all.length > 0}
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
