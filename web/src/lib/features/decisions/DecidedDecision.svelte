<script lang="ts">
	/** A decided one in the task panel: one line with the answer, the rest on demand. */
	import { Check, ChevronDown, Ellipsis, Pencil, RotateCcw, Trash2 } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { slide } from 'svelte/transition';
	import type { Decision, Id } from '$lib/api';
	import { Avatar, confirm, IconButton, Menu, MenuItem } from '$lib/components/ui';
	import { formatMoney, formatRelative, t as core } from '$lib/i18n/index.svelte';
	import { useCurrency } from './currency';
	import DecisionBody from './DecisionBody.svelte';
	import type { TaskDecisionList } from './decisions.svelte';
	import { hasFormDraft, newOptionField, optionField, questionField } from './drafts';
	import { chosenOption } from './logic';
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
	const drafted = (field: string) =>
		untrack(() => canEdit && hasFormDraft(decision.task_id, field));
	let editing = $state(untrack(() => drafted(questionField(decision.id))));
	// Something half-written in it does not stay hidden.
	let open = $state(
		untrack(
			() =>
				editing ||
				drafted(newOptionField(decision.id)) ||
				decision.options.some((o) => drafted(optionField(o.id)))
		)
	);
	const currency = useCurrency();
	const chosen = $derived(chosenOption(decision));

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

<article class="rounded-xl border border-line bg-surface shadow-xs">
	<div class="relative flex items-center gap-3 rounded-xl py-2.5 pr-2 pl-3.5 hover:bg-hover">
		<span
			class="inline-flex size-5 shrink-0 items-center justify-center rounded-full bg-success-soft text-success-text"
			aria-hidden="true"
		>
			<Check size={13} strokeWidth={3} />
		</span>
		<button
			type="button"
			class="min-w-0 flex-1 text-left outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-ring"
			aria-expanded={open}
			aria-controls="{uid}-body"
			onclick={() => (open = !open)}
		>
			<span class="block text-[0.8125rem] leading-5 [overflow-wrap:anywhere] text-muted">
				{decision.question}
			</span>
			<span class="block text-sm leading-5 font-semibold [overflow-wrap:anywhere] text-fg">
				{chosen?.title}
				{#if chosen && chosen.price_cents !== null}
					<span class="text-muted tabular" data-price>
						· {formatMoney(chosen.price_cents, currency(), { whole: true })}
					</span>
				{/if}
			</span>
		</button>
		{#if decision.decided_by && decision.decided_at}
			<span class="relative z-10 flex shrink-0 items-center gap-2 text-xs text-muted">
				<span class="phone:hidden">{formatRelative(decision.decided_at)}</span>
				<Avatar user={decision.decided_by} tooltip />
			</span>
		{/if}
		{#if canEdit}
			<span class="relative z-10 flex">
				<Menu align="end">
					{#snippet trigger(props)}
						<IconButton {...props} icon={Ellipsis} size="sm" label={t('decision.actions')} />
					{/snippet}
					<MenuItem icon={RotateCcw} onselect={() => list.reopen(decision.id)}>
						{t('decision.reopen')}
					</MenuItem>
					<MenuItem
						icon={Pencil}
						onselect={() => {
							open = true;
							editing = true;
						}}
					>
						{t('decision.edit')}
					</MenuItem>
					<MenuItem icon={Trash2} danger onselect={remove}>{t('decision.delete')}</MenuItem>
				</Menu>
			</span>
		{/if}
		<ChevronDown
			size={16}
			class="mr-1 shrink-0 text-subtle transition-transform duration-200 {open ? 'rotate-180' : ''}"
			aria-hidden="true"
		/>
	</div>
	{#if open}
		<div
			id="{uid}-body"
			transition:slide={{ duration: prefersReducedMotion.current ? 0 : 220, easing: cubicOut }}
		>
			<div class="flex flex-col gap-4 border-t border-line p-3.5">
				{#if editing}
					<QuestionForm
						{decision}
						{projectId}
						onsave={(data) => list.update(decision.id, data)}
						onclose={() => (editing = false)}
					/>
				{/if}
				<DecisionBody {list} {decision} {projectId} {canEdit} />
			</div>
		</div>
	{/if}
</article>
