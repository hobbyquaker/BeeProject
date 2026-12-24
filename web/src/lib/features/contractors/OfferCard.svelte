<script lang="ts">
	/** One offer in the comparison. */
	import { CalendarDays, Check, Hourglass } from '@lucide/svelte';
	import { Badge, Button } from '$lib/components/ui';
	import CommissionForm from './CommissionForm.svelte';
	import CommissionMenu from './CommissionMenu.svelte';
	import CommissionNote from './CommissionNote.svelte';
	import ContactLinks from './ContactLinks.svelte';
	import { formatPeriod, headingOf, money } from './format';
	import { changes, draftOf, quietDays, type Offer } from './logic';
	import { t } from './messages';
	import Payments from './Payments.svelte';
	import StepQuestion from './StepQuestion.svelte';
	import { StepRunner } from './steps.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		offer: Offer;
		store: CommissionData;
		currency: string;
		canEdit: boolean;
		editing: boolean;
		onanother?: () => void;
	}
	let { offer, store, currency, canEdit, editing = $bindable(), onanother }: Props = $props();

	const c = $derived(offer.commission);
	const step = new StepRunner(
		() => c,
		() => store,
		{ edit: () => (editing = true) }
	);
</script>

<article
	class="flex h-full flex-col rounded-lg border bg-surface p-3.5 {offer.cheapest
		? 'border-accent'
		: 'border-line'}"
>
	{#if editing}
		<CommissionForm
			taskId={c.task_id}
			initial={draftOf(c)}
			contractor={c.contractor}
			hasPayments={c.payments.length > 0}
			{currency}
			editing
			onsave={async (d) => {
				await store.update(c, changes(c, d));
				editing = false;
			}}
			oncancel={() => (editing = false)}
		/>
	{:else}
		<header class="flex items-start gap-2">
			<div class="min-w-0 flex-1">
				<h4 class="leading-5 font-semibold [overflow-wrap:anywhere] text-fg">{headingOf(c)}</h4>
				{#if c.contractor?.trade}
					<p class="truncate text-xs text-muted">{c.contractor.trade}</p>
				{/if}
			</div>
			{#if canEdit}
				<CommissionMenu
					commission={c}
					{store}
					{step}
					{onanother}
					onedit={() => (editing = true)}
					class="-mt-1 -mr-1.5"
				/>
			{/if}
		</header>

		<div class="mt-2.5 @md:min-h-12">
			{#if c.quote_cents !== null}
				<p class="flex flex-wrap items-center gap-x-2 gap-y-1">
					<span class="text-xl leading-7 font-semibold tracking-tight text-fg tabular">
						{money(c.quote_cents, currency)}
					</span>
					{#if offer.cheapest}
						<Badge tone="accent" size="sm">{t('compare.cheapest')}</Badge>
					{/if}
				</p>
				{#if offer.more}
					<p class="text-xs text-muted tabular">
						{t('compare.more', { money: money(offer.more, currency) })}
					</p>
				{/if}
			{:else}
				<p class="flex items-center gap-1.5 leading-7 font-medium text-muted">
					{#if c.state === 'requested'}<Hourglass size={14} aria-hidden="true" />{/if}
					{c.state === 'requested' ? t('compare.waiting') : t('compare.noPrice')}
				</p>
				{#if c.state === 'requested'}
					<p class="text-xs text-muted">{t('quiet', { count: quietDays(c) })}</p>
				{/if}
			{/if}
		</div>

		<div class="mt-2 flex flex-1 flex-col gap-2">
			{#if c.appointment_start}
				<p class="flex items-center gap-1.5 text-[0.8125rem] text-muted">
					<CalendarDays size={13} class="shrink-0" aria-hidden="true" />
					{formatPeriod(c.appointment_start, c.appointment_end)}
				</p>
			{/if}
			{#if c.contractor}<ContactLinks contractor={c.contractor} short />{/if}
			<Payments commission={c} {currency} />
			{#if c.note}<CommissionNote note={c.note} />{/if}
		</div>

		{#if canEdit}
			<div class="mt-3">
				{#if step.asking}
					<StepQuestion {step} {currency} />
				{:else if c.state === 'quoted'}
					<Button block icon={Check} loading={step.busy} onclick={() => step.start('decide')}>
						{t('compare.take')}
					</Button>
				{:else}
					<Button block variant="ghost" onclick={() => step.start('wait_quote')}>
						{t('do.wait_quote')}
					</Button>
				{/if}
			</div>
		{/if}
	{/if}
</article>
