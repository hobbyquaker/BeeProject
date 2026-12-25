<script lang="ts">
	/**
	 * A decision this task waits for, whatever is chosen: its state, its options with one line to add
	 * more, and, where it is on another task, the way to depend on one option only.
	 */
	import { Check, CircleHelp, Lock, Plus, X } from '@lucide/svelte';
	import { tick } from 'svelte';
	import { api, isRestricted, type DecisionDependency, type Id } from '$lib/api';
	import { Button, IconButton, Input, Menu, MenuItem } from '$lib/components/ui';
	import { formKeys } from '$lib/features/decisions/escape';
	import { MAX_OPTIONS, MAX_TITLE } from '$lib/features/decisions/logic';
	import { questionOf } from '$lib/features/decisions/need';
	import { stayAt } from '$lib/utils/stayAt';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import { titleOf } from './title';

	interface Props {
		taskId: Id;
		dependency: DecisionDependency;
		/** It was just made here: start with the line for its options. */
		asking?: boolean;
		onasked?: () => void;
	}
	let { taskId, dependency: d, asking = false, onasked }: Props = $props();
	const panel = usePanel();
	const detail = $derived(panel.detail);

	const own = $derived(d.task.id === taskId);
	const question = $derived(questionOf({ question: d.question, ref: d.task.ref }));
	/** Options can be added to a decision of this project; of another one the rights are not known here. */
	const canAdd = $derived(
		panel.canEdit &&
			d.state === 'open' &&
			!isRestricted(d.task) &&
			d.task.project_id === detail.task?.project_id &&
			d.options.length < MAX_OPTIONS
	);

	let adding = $state(false);
	let title = $state('');
	let saving = $state(false);
	let input = $state<HTMLInputElement | null>(null);
	let row = $state<HTMLElement>();
	const again = () => row?.querySelector<HTMLElement>('[data-add-option]')?.focus();

	async function start() {
		adding = true;
		await tick();
		input?.focus();
	}
	$effect(() => {
		if (!asking || !canAdd) return;
		// The section with the new decision appears above and pushes this away.
		void start().then(() => stayAt(() => row, 'nearest'));
		onasked?.();
	});
	async function add() {
		const text = title.trim();
		if (!text) return close();
		if (saving) return;
		saving = true;
		const done = await detail.change(() => api.decisions.addOption(d.decision_id, { title: text }));
		saving = false;
		if (!done) return;
		title = '';
		input?.focus();
	}
	function close() {
		adding = false;
		title = '';
	}
	/** Escape: the keyboard goes on where the line was. */
	async function leave() {
		close();
		await tick();
		again();
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'Enter' || e.isComposing) return;
		e.preventDefault();
		void add();
	}
</script>

<div
	bind:this={row}
	class="group/row relative flex scroll-my-4 items-start gap-2.5 px-3 py-2"
	data-waits-for={d.decision_id}
>
	{#if isRestricted(d.task)}
		<Lock size={14} class="mt-[0.2rem] shrink-0 text-subtle" aria-hidden="true" />
	{:else if d.state === 'open'}
		<CircleHelp size={15} class="mt-0.5 shrink-0 text-accent-text" aria-hidden="true" />
	{:else}
		<Check
			size={15}
			strokeWidth={2.6}
			class="mt-0.5 shrink-0 text-success-text"
			aria-hidden="true"
		/>
	{/if}
	<div class="min-w-0 flex-1">
		<p class="pr-7 text-sm leading-5 [overflow-wrap:anywhere]">
			{#if isRestricted(d.task)}
				<span class="text-muted">{question}</span>
			{:else}
				<a href={panel.href(d.task.ref, 'decisions')} class="text-fg hover:underline">{question}</a>
			{/if}
			<span class="text-xs text-muted">
				· {d.state === 'open'
					? t('wait.open')
					: d.chosen
						? t('wait.decidedFor', { chosen: d.chosen })
						: t('wait.decided')}
				{#if !isRestricted(d.task)}
					· {own ? t('wait.own') : titleOf(d.task)}
				{/if}
			</span>
		</p>
		{#if d.state === 'open' && !isRestricted(d.task)}
			<div class="mt-1 flex flex-wrap items-center gap-x-1.5 gap-y-1 text-[0.8125rem]">
				{#each d.options as o (o.id)}
					<span
						class="inline-flex min-h-6 max-w-full items-center rounded-md border border-dashed border-line-strong px-2 text-fg"
					>
						<span class="min-w-0 truncate">{o.title}</span>
					</span>
				{:else}
					{#if !adding}<span class="text-muted">{t('wait.noOptions')}</span>{/if}
				{/each}
				{#if canAdd && !adding}
					<Button
						size="sm"
						variant="ghost"
						icon={Plus}
						data-add-option
						aria-label={t('wait.addOptionTo', { question })}
						onclick={() => void start()}
					>
						{t('wait.addOption')}
					</Button>
				{/if}
				{#if panel.canEdit && !own && d.options.length}
					<Menu align="start">
						{#snippet trigger(props)}
							<Button
								{...props}
								size="sm"
								variant="ghost"
								aria-label={t('wait.onlyForLabel', { question })}
							>
								{t('wait.onlyFor')}
							</Button>
						{/snippet}
						{#each d.options as o (o.id)}
							<MenuItem
								onselect={() => void detail.change(() => api.tasks.addOption(taskId, o.id))}
							>
								{t('wait.onlyIf', { option: o.title })}
							</MenuItem>
						{/each}
					</Menu>
				{/if}
			</div>
			{#if adding && canAdd}
				<div
					class="mt-1.5 flex max-w-md items-center gap-1.5"
					{@attach formKeys({ escape: () => void leave() })}
				>
					<Input
						bind:ref={input}
						bind:value={title}
						class="min-w-0 flex-1"
						aria-label={t('wait.addOptionTo', { question })}
						placeholder={t('wait.optionPlaceholder')}
						maxlength={MAX_TITLE}
						autocomplete="off"
						{onkeydown}
						onblur={() => !title.trim() && !saving && close()}
					/>
				</div>
			{/if}
		{/if}
	</div>
	{#if panel.canEdit}
		<IconButton
			icon={X}
			size="sm"
			label={t('wait.remove', { question })}
			class="absolute top-1 right-2 bg-raised opacity-0 shadow-xs group-hover/row:opacity-100 focus-visible:opacity-100 touch:right-1 touch:bg-transparent touch:opacity-100 touch:shadow-none"
			onclick={() => void detail.change(() => api.tasks.removeDecision(taskId, d.decision_id))}
		/>
	{/if}
</div>
