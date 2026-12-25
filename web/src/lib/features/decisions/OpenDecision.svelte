<script lang="ts">
	/** An open decision in the task panel: the question on top, everything to answer it below. */
	import { CircleHelp, Ellipsis, Pencil, Trash2 } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import type { Decision, Id } from '$lib/api';
	import { confirm, IconButton, Menu, MenuItem } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import DecisionBody from './DecisionBody.svelte';
	import type { TaskDecisionList } from './decisions.svelte';
	import { hasFormDraft, questionField } from './drafts';
	import { t } from './messages';
	import QuestionForm from './QuestionForm.svelte';

	interface Props {
		list: TaskDecisionList;
		decision: Decision;
		projectId: Id;
		canEdit: boolean;
	}
	let { list, decision, projectId, canEdit }: Props = $props();

	const uid = $props.id();
	let editing = $state(
		untrack(() => canEdit && hasFormDraft(decision.task_id, questionField(decision.id)))
	);

	async function remove() {
		const waiting = new Set(decision.options.flatMap((o) => o.tasks.map((x) => x.id))).size;
		const sure = await confirm({
			title: t('decision.deleteTitle'),
			body: waiting
				? `${t('decision.deleteBody')} ${t('need.deleteDecision', { count: waiting })}`
				: t('decision.deleteBody'),
			confirmLabel: core('common.delete'),
			danger: true
		});
		if (sure) await list.remove(decision.id);
	}
</script>

<article
	class="relative flex flex-col gap-3 overflow-hidden rounded-xl border border-accent/55 bg-surface p-4 shadow-sm"
	aria-labelledby="{uid}-q"
>
	<div
		class="pointer-events-none absolute inset-0 bg-gradient-to-b from-accent-soft to-transparent to-[7rem]"
		aria-hidden="true"
	></div>
	{#if editing}
		<div class="relative">
			<QuestionForm
				{decision}
				{projectId}
				onsave={(data) => list.update(decision.id, data)}
				onclose={() => (editing = false)}
			/>
		</div>
	{:else}
		<header class="relative flex items-start gap-2.5">
			<CircleHelp size={20} class="mt-0.5 shrink-0 text-accent-text" aria-hidden="true" />
			<h4
				id="{uid}-q"
				class="min-w-0 flex-1 text-base leading-6 font-semibold tracking-tight [overflow-wrap:anywhere] text-fg"
			>
				{decision.question}
			</h4>
			{#if canEdit}
				<Menu align="end">
					{#snippet trigger(props)}
						<IconButton
							{...props}
							icon={Ellipsis}
							size="sm"
							label={t('decision.actions')}
							class="-mt-0.5 -mr-1.5"
						/>
					{/snippet}
					<MenuItem icon={Pencil} onselect={() => (editing = true)}>{t('decision.edit')}</MenuItem>
					<MenuItem icon={Trash2} danger onselect={remove}>{t('decision.delete')}</MenuItem>
				</Menu>
			{/if}
		</header>
	{/if}
	<div class="relative">
		<DecisionBody {list} {decision} {projectId} {canEdit} />
	</div>
</article>
