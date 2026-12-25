<script lang="ts">
	/**
	 * The projects on screen, each with its colour, key and name: what the colours in the view mean, and
	 * switches to leave some of them out. On a phone lying on its side there is no height for a row of
	 * its own: there it is a button that opens them.
	 */
	import { ChevronDown } from '@lucide/svelte';
	import { AllProjectsTile, Button, Popover, ProjectMark } from '$lib/components/ui';
	import { inPhoneFrame, phone } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { allProjects } from '$lib/stores/allProjects.svelte';
	import { projectFilter } from './filter.svelte';
	import { t } from './messages';

	interface Props {
		/** The button without its word, where the line is full. */
		small?: boolean;
		class?: string;
	}
	let { small = false, class: className = '' }: Props = $props();

	const onPhone = inPhoneFrame();
	const count = $derived(
		projectFilter.active ? `${projectFilter.shown.length}/${allProjects.list.length}` : ''
	);
</script>

{#snippet chips()}
	{#each allProjects.list as project (project.id)}
		{const on = $derived(projectFilter.has(project.id))}
		<button
			type="button"
			aria-pressed={on}
			aria-label={t('filter.show', { name: project.name })}
			class="inline-flex h-8 max-w-60 shrink-0 items-center gap-2 rounded-full border py-1 pr-3 pl-1.5 text-[0.8125rem] transition-colors touch:h-10 touch:pr-3.5 touch:pl-2 {on
				? 'border-line-strong bg-surface text-fg shadow-xs hover:bg-hover'
				: 'border-dashed border-line-strong text-muted hover:text-fg'}"
			onclick={() => projectFilter.toggle(project.id)}
		>
			<ProjectMark
				{project}
				as="chip"
				class="!rounded-full {on
					? ''
					: '!bg-transparent !text-subtle ring-1 ring-line-strong ring-inset'}"
			/>
			<span class="truncate {on ? '' : 'line-through decoration-line-strong'}">{project.name}</span>
		</button>
	{/each}
	{#if projectFilter.active}
		<Button variant="ghost" size="sm" class="shrink-0" onclick={projectFilter.showAll}>
			{t('filter.all')}
		</Button>
	{/if}
{/snippet}

{#if onPhone && phone.lying}
	<Popover label={t('filter.label')} class="p-3">
		{#snippet trigger(props)}
			<Button
				{...props}
				variant={small ? 'ghost' : 'secondary'}
				class="gap-1.5 px-2!"
				aria-label="{t('filter.label')}{count ? `, ${count}` : ''}"
			>
				<AllProjectsTile projects={projectFilter.shown} size="sm" />
				{#if !small}<span>{core('nav.projects')}</span>{/if}
				{#if count}<span class="tabular">{count}</span>{/if}
				<ChevronDown size={14} class="shrink-0" aria-hidden="true" />
			</Button>
		{/snippet}
		<div
			role="group"
			aria-label={t('filter.label')}
			class="flex max-w-[min(30rem,calc(100vw-6rem))] flex-wrap items-center gap-2"
		>
			{@render chips()}
		</div>
	</Popover>
{:else}
	<div
		role="group"
		aria-label={t('filter.label')}
		class="flex min-w-0 items-center gap-1.5 sm:flex-wrap phone:[scrollbar-width:none] phone:overflow-x-auto {className}"
	>
		{@render chips()}
	</div>
{/if}
