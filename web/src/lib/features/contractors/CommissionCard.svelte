<script lang="ts">
	/**
	 * One booking with everything about it: who, how far, what it costs, when, the note, and the
	 * next step as a button. Used in the task's section and, unfolded, in the overview's list.
	 */
	import { CalendarDays, ChevronUp, ListTree, UserPlus } from '@lucide/svelte';
	import type { Commission } from '$lib/api';
	import { Badge, Button, Countdown, IconButton } from '$lib/components/ui';
	import { tasks } from '$lib/stores/tasks.svelte';
	import CommissionForm from './CommissionForm.svelte';
	import CommissionMenu from './CommissionMenu.svelte';
	import CommissionNote from './CommissionNote.svelte';
	import ContactLinks from './ContactLinks.svelte';
	import { appointmentText, headingOf, money, nameOf } from './format';
	import {
		amount,
		changes,
		draftOf,
		isBooked,
		isOffer,
		partlyPaid,
		quietDays,
		stepOf
	} from './logic';
	import { t } from './messages';
	import PaymentForm from './PaymentForm.svelte';
	import Payments from './Payments.svelte';
	import StageTrack from './StageTrack.svelte';
	import StateBadge from './StateBadge.svelte';
	import StepQuestion from './StepQuestion.svelte';
	import { apply, book, StepRunner } from './steps.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		commission: Commission;
		store: CommissionData;
		currency: string;
		canEdit: boolean;
		onanother?: () => void;
		/** Shows a button that folds it up again (the overview's list). */
		oncollapse?: () => void;
	}
	let { commission: c, store, currency, canEdit, onanother, oncollapse }: Props = $props();

	let editing = $state<'title' | 'who' | null>(null);
	const step = new StepRunner(
		() => c,
		() => store,
		{ edit: () => (editing = 'who') }
	);
	const next = $derived(stepOf(c));
	/** A date that is still ahead needs no click. */
	const button = $derived(next && next !== 'appointment' ? next : null);
	const cents = $derived(amount(c));
	/** Booked work can be done at any time, also before its day. */
	const finishes = $derived(
		c.state === 'commissioned' && next !== 'running' && next !== 'confirm_done'
	);
	/** Booked, and not everything is paid. */
	const payable = $derived(isBooked(c) && !c.paid);
	/** Next to subtasks, booked work is best one of them: then the others can wait for it. */
	const splits = $derived.by(() => {
		const task = tasks.get(c.task_id);
		return (
			c.state === 'commissioned' &&
			task?.parent_id === null &&
			task.subtask_count > task.subtask_done_count
		);
	});
	const over = $derived(c.state === 'done' || c.state === 'rejected');
</script>

{#if editing}
	<div class="bg-sunken/60 p-3.5 sm:p-4">
		<CommissionForm
			taskId={c.task_id}
			initial={draftOf(c)}
			contractor={c.contractor}
			hasPayments={c.payments.length > 0}
			{currency}
			focus={editing}
			editing
			onsave={async (d) => {
				await store.update(c, changes(c, d));
				editing = null;
			}}
			oncancel={() => (editing = null)}
		/>
	</div>
{:else}
	<article class="flex flex-col gap-3 p-3.5 sm:p-4">
		<header class="flex items-start gap-2">
			<div class="min-w-0 flex-1">
				<h4 class="leading-5 font-semibold [overflow-wrap:anywhere] text-fg">
					{c.title || headingOf(c)}
				</h4>
				<p class="mt-0.5 text-[0.8125rem] text-muted">
					{#if !c.title}
						{c.contractor?.trade ?? ''}
					{:else if c.contractor}
						<span class="text-fg">{c.contractor.name}</span>{#if c.contractor.trade}<span
								class="before:mx-1.5 before:content-['·']"
							>
								{c.contractor.trade}
							</span>{/if}
					{:else}
						{t('nobody')}
					{/if}
				</p>
			</div>
			{#if cents !== null}
				<div class="shrink-0 text-right">
					<p
						class="leading-5 font-semibold tabular {c.state === 'rejected'
							? 'text-subtle line-through'
							: 'text-fg'}"
					>
						{money(cents, currency)}
					</p>
					{#if c.final_cents !== null && c.quote_cents !== null && c.final_cents !== c.quote_cents}
						<p class="mt-0.5 text-xs text-muted tabular">
							{t('card.quote', { money: money(c.quote_cents, currency) })}
						</p>
					{/if}
				</div>
			{/if}
			{#if canEdit}
				<CommissionMenu
					commission={c}
					{store}
					{step}
					{onanother}
					onedit={() => (editing = 'title')}
					class="-mt-1 -mr-1.5"
				/>
			{/if}
			{#if oncollapse}
				<IconButton
					icon={ChevronUp}
					size="sm"
					label={t('card.collapse', { name: nameOf(c) })}
					aria-expanded="true"
					class="-mt-1 -mr-1.5"
					onclick={oncollapse}
				/>
			{/if}
		</header>

		{#if c.state === 'rejected'}
			<div><StateBadge commission={c} /></div>
		{:else}
			<StageTrack
				commission={c}
				{canEdit}
				onpick={(state) =>
					void step.run(() =>
						state === 'commissioned' && !isBooked(c) ? book(store, c) : apply(store, c, { state })
					)}
			/>
		{/if}

		{#if c.appointment_start || c.contractor || c.payments.length > 0 || c.state === 'requested'}
			<div class="flex flex-col gap-2">
				{#if c.appointment_start}
					<p class="flex flex-wrap items-center gap-x-2 gap-y-1 text-[0.8125rem] text-fg">
						<CalendarDays size={14} class="shrink-0 text-muted" aria-hidden="true" />
						{appointmentText(c)}
						{#if !over}
							<Countdown date={c.appointment_start} variant="text" class="text-muted" />
						{/if}
						{#if isOffer(c) || c.state === 'planned'}
							<Badge size="sm">{t('card.tentative')}</Badge>
						{/if}
					</p>
				{/if}
				{#if c.state === 'requested'}
					<p class="text-[0.8125rem] text-muted">{t('quiet', { count: quietDays(c) })}</p>
				{/if}
				{#if c.contractor}<ContactLinks contractor={c.contractor} />{/if}
				<Payments
					commission={c}
					{currency}
					onpick={canEdit
						? (p) => {
								step.asking = null;
								step.paying = p;
							}
						: undefined}
				/>
			</div>
		{/if}

		{#if c.note}<CommissionNote note={c.note} />{/if}

		{#if canEdit}
			{#if step.paying}
				{#key step.paying}
					<PaymentForm
						commission={c}
						payment={step.paying === 'new' ? null : step.paying}
						{store}
						{currency}
						onclose={() => (step.paying = null)}
					/>
				{/key}
			{:else if step.asking}
				<StepQuestion {step} {currency} />
			{:else if button || finishes || payable || splits}
				<div class="flex flex-wrap gap-2">
					{#if button}
						<Button
							size="sm"
							loading={step.busy}
							data-testid="booking-step"
							onclick={() => step.start(button)}
						>
							{button === 'running'
								? t('do.confirm_done')
								: button === 'chase'
									? t('do.wait_quote')
									: button === 'pay' && partlyPaid(c)
										? t('do.payRest')
										: t(`do.${button}`)}
						</Button>
					{/if}
					{#if finishes}
						<Button
							size="sm"
							variant={button ? 'ghost' : 'secondary'}
							disabled={step.busy}
							data-testid="booking-done"
							onclick={() => step.start('confirm_done')}
						>
							{t('do.confirm_done')}
						</Button>
					{/if}
					{#if payable}
						<Button
							size="sm"
							variant={button || finishes ? 'ghost' : 'secondary'}
							data-testid="booking-payment"
							onclick={() => (step.paying = 'new')}
						>
							{t('do.payment')}
						</Button>
					{/if}
					{#if onanother && (isOffer(c) || (c.state === 'planned' && c.contractor))}
						<Button size="sm" variant="ghost" icon={UserPlus} onclick={onanother}>
							{t('compare.another')}
						</Button>
					{/if}
					{#if splits}
						<Button
							size="sm"
							variant="ghost"
							icon={ListTree}
							disabled={step.busy}
							title={t('form.asSubtaskHint')}
							onclick={() => step.split()}
						>
							{t('card.split')}
						</Button>
					{/if}
				</div>
			{/if}
		{/if}
	</article>
{/if}
