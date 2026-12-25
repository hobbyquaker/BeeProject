<script lang="ts">
	/** A project on the overview: the whole card opens the board, on a phone the view one was in. */
	import {
		ArchiveRestore,
		CircleCheckBig,
		Copy,
		Ellipsis,
		ListTodo,
		SlidersHorizontal
	} from '@lucide/svelte';
	import type { Project } from '$lib/api';
	import { projectHref } from '$lib/components/shell/nav';
	import {
		AvatarStack,
		Button,
		Card,
		Countdown,
		IconButton,
		Menu,
		MenuItem,
		ProjectTile
	} from '$lib/components/ui';
	import { inPhoneFrame } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { duplicateProject } from './duplicate-project.svelte';
	import { excerpt } from './logic';
	import { t } from './messages';

	interface Props {
		project: Project;
		/** Set for archived projects the person may bring back. */
		onrestore?: () => void;
		restoring?: boolean;
	}
	let { project, onrestore, restoring = false }: Props = $props();

	const onPhone = inPhoneFrame();
	const teaser = $derived(excerpt(project.description));
	const people = $derived(project.members.map((m) => m.user));
</script>

<Card
	interactive
	class="group relative flex h-full flex-col focus-within:border-line-strong sm:min-h-40 {project.archived
		? 'opacity-80 hover:opacity-100'
		: ''}"
>
	<div class="flex items-start gap-3.5">
		<ProjectTile {project} size="lg" class={project.archived ? 'grayscale' : ''} />
		<div class="min-w-0 flex-1">
			<h2 class="line-clamp-2 text-base leading-6 font-semibold text-fg">
				<!-- The link covers the card; what must stay clickable or hoverable sits above it. -->
				<a
					href={onPhone ? `/m/${project.key}` : projectHref(project.key)}
					class="outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
				>
					{project.name}
				</a>
			</h2>
			<div class="mt-0.5 flex min-h-6 items-center gap-2.5">
				<span class="font-mono text-xs text-subtle">{project.key}</span>
				{#if project.target_date && !project.archived}
					<span class="relative z-10 inline-flex"><Countdown date={project.target_date} /></span>
				{/if}
			</div>
		</div>
		<div class="relative z-10 -mt-1 -mr-1.5">
			<Menu align="end">
				{#snippet trigger(props)}
					<IconButton
						{...props}
						icon={Ellipsis}
						size="sm"
						label={t('card.actions', { name: project.name })}
						tooltip={false}
					/>
				{/snippet}
				<MenuItem icon={Copy} onselect={() => duplicateProject.open(project)}>
					{t('duplicate.action')}
				</MenuItem>
				<MenuItem icon={SlidersHorizontal} href={projectHref(project.key, 'settings')}>
					{t('settings.title')}
				</MenuItem>
			</Menu>
		</div>
	</div>

	{#if teaser}
		<p class="mt-3 line-clamp-2 text-[0.8125rem] leading-5 text-muted">{teaser}</p>
	{/if}

	<div class="mt-auto flex min-h-6 items-center justify-between gap-3 pt-4">
		<p class="flex items-center gap-1.5 text-[0.8125rem] text-muted tabular">
			{#if project.open_task_count > 0}
				<ListTodo size={15} class="text-subtle" aria-hidden="true" />
				{core('nav.openTasks', { count: project.open_task_count })}
			{:else}
				<CircleCheckBig size={15} class="text-subtle" aria-hidden="true" />
				{t('card.allDone')}
			{/if}
		</p>
		{#if onrestore}
			<div class="relative z-10">
				<Button size="sm" icon={ArchiveRestore} loading={restoring} onclick={onrestore}>
					{t('archived.restore')}
				</Button>
			</div>
		{:else}
			<div class="relative z-10" role="group" aria-label={t('card.members')}>
				<AvatarStack users={people} max={5} />
			</div>
		{/if}
	</div>
</Card>
