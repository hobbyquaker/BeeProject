<script lang="ts">
	/**
	 * The decisions of one task: open ones ready to be answered, decided ones as one line each.
	 * Loads its own data and follows live updates. Mounted by the task panel (task 13).
	 *
	 *   <TaskDecisions taskId={task.id} />
	 *
	 * Project, currency and rights come from the open project; pass them where there is none (/m).
	 */
	import { Plus, Scale } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade } from 'svelte/transition';
	import { flip } from 'svelte/animate';
	import type { Id } from '$lib/api';
	import { Badge, Button, IconButton, Skeleton } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { provideCurrency } from './currency';
	import DecidedDecision from './DecidedDecision.svelte';
	import DecisionForm from './DecisionForm.svelte';
	import { TaskDecisionList } from './decisions.svelte';
	import { draftOf } from './drafts';
	import { t } from './messages';
	import OpenDecision from './OpenDecision.svelte';

	interface Props {
		taskId: Id;
		projectId?: Id | null;
		canEdit?: boolean;
		/** The currency of the options' prices (ISO 4217); the open project's by default. */
		currency?: string;
		/** Leave the section's own heading out (the host has one). */
		heading?: boolean;
		class?: string;
	}
	let {
		taskId,
		projectId = currentProject.id,
		canEdit = currentProject.canEdit,
		currency,
		heading = true,
		class: className = ''
	}: Props = $props();

	const uid = $props.id();
	provideCurrency(() => currency);
	const list = new TaskDecisionList();
	$effect(() => list.open(taskId));
	$effect(() => list.connect());

	// A half-written decision is still there after the panel was closed or the page reloaded.
	let adding = $derived.by(() => {
		const id = taskId;
		return untrack(() => draftOf(id) !== undefined);
	});

	const openCount = $derived(list.all.filter((d) => d.state === 'open').length);
	const writing = $derived(adding && canEdit && projectId !== null);
	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);
</script>

<section
	class="flex flex-col gap-3 {className}"
	aria-labelledby={heading ? `${uid}-title` : undefined}
	aria-label={heading ? undefined : t('section.title')}
>
	{#if heading}
		<header class="flex min-h-7 items-center justify-between gap-3">
			<h3 id="{uid}-title" class="flex items-center gap-2 text-sm font-semibold text-fg">
				<Scale size={16} class="text-muted" aria-hidden="true" />
				{t('section.title')}
				{#if openCount > 0}
					<Badge tone="accent" size="sm">{t('section.open', { count: openCount })}</Badge>
				{/if}
			</h3>
			{#if canEdit && !writing && list.all.length > 0}
				<IconButton
					icon={Plus}
					size="sm"
					label={t('section.add')}
					onclick={() => (adding = true)}
				/>
			{/if}
		</header>
	{/if}

	{#if list.error}
		<p class="flex flex-wrap items-center gap-3 text-[0.8125rem] text-muted">
			{t('section.loadError')}
			<Button size="sm" onclick={() => list.reload()}>{core('common.retry')}</Button>
		</p>
	{:else if !list.loaded}
		<Skeleton class="h-12 w-full rounded-xl" />
	{:else}
		{#each list.all as decision (decision.id)}
			<div
				animate:flip={{ duration: ms(320), easing: cubicOut }}
				in:fade={{ duration: ms(200) }}
				out:fade={{ duration: ms(140) }}
			>
				{#if decision.state === 'open'}
					<OpenDecision {list} {decision} projectId={projectId ?? 0} {canEdit} />
				{:else}
					<DecidedDecision {list} {decision} projectId={projectId ?? 0} {canEdit} />
				{/if}
			</div>
		{/each}
		{#if writing}
			{#key taskId}
				<DecisionForm
					{taskId}
					projectId={projectId!}
					onsave={list.create}
					onclose={() => (adding = false)}
				/>
			{/key}
		{:else if list.all.length === 0}
			<div
				class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-xl border border-dashed border-line-strong px-4 py-3"
			>
				<p class="min-w-0 flex-1 basis-52 text-[0.8125rem] text-pretty text-muted">
					{t('section.empty')}
				</p>
				{#if canEdit}
					<Button size="sm" icon={Plus} onclick={() => (adding = true)}>{t('section.add')}</Button>
				{/if}
			</div>
		{:else if !heading && canEdit}
			<div>
				<Button size="sm" variant="ghost" icon={Plus} onclick={() => (adding = true)}>
					{t('section.add')}
				</Button>
			</div>
		{/if}
	{/if}
</section>
