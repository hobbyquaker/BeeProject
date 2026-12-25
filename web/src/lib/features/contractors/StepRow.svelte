<script lang="ts">
	/** One thing to do next: what, for which task, how much; done right here. */
	import {
		BellRing,
		CalendarClock,
		CalendarPlus,
		CircleCheckBig,
		CircleSlash,
		Hourglass,
		Scale,
		Search,
		Send,
		UserX,
		Wallet
	} from '@lucide/svelte';
	import { Button, Dialog, PriorityIcon, TaskRef } from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import CommissionForm from './CommissionForm.svelte';
	import ContactLinks from './ContactLinks.svelte';
	import { formatPeriod, money, nameOf, names, titleOf } from './format';
	import {
		amount,
		changes,
		draftOf,
		partlyPaid,
		quietDays,
		type Step,
		type StepKind
	} from './logic';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { t } from './messages';
	import OfferCompare from './OfferCompare.svelte';
	import StepQuestion from './StepQuestion.svelte';
	import { StepRunner, turnDown } from './steps.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		step: Step;
		store: CommissionData;
		currency: string;
		canEdit: boolean;
	}
	let { step, store, currency, canEdit }: Props = $props();

	const ICONS: Record<StepKind, IconComponent> = {
		find: Search,
		ask: Send,
		wait_quote: Hourglass,
		chase: BellRing,
		decide: Scale,
		compare: Scale,
		turn_down: UserX,
		drop: CircleSlash,
		make_appointment: CalendarPlus,
		appointment: CalendarClock,
		running: CalendarClock,
		confirm_done: CircleCheckBig,
		pay: Wallet
	};

	const c = $derived(step.commissions[0]);
	const kind = $derived(step.kind);
	const several = $derived(step.commissions.length > 1);
	const Icon = $derived(ICONS[kind]);
	const waits = $derived(kind === 'wait_quote' || kind === 'running');

	let editing = $state(false);
	let comparing = $state(false);
	const runner = new StepRunner(
		() => c,
		() => store,
		{ edit: () => (editing = true) }
	);

	const headline = $derived.by(() => {
		switch (kind) {
			case 'find':
				return t('step.find');
			case 'drop':
				return c.contractor ? t('step.drop', { who: c.contractor.name }) : t('step.dropNobody');
			case 'compare':
				return t('step.compare', {
					count: step.commissions.filter((x) => x.state === 'quoted').length
				});
			case 'wait_quote':
				return several
					? t('step.wait_quotes', { count: step.commissions.length })
					: t('step.wait_quote', { who: nameOf(c) });
			case 'turn_down':
			case 'chase':
				return t(`step.${kind}`, { who: names(step.commissions) });
			case 'pay':
				return t(partlyPaid(c) ? 'step.payRest' : 'step.pay', { who: nameOf(c) });
			default:
				return t(`step.${kind}`, { who: nameOf(c) });
		}
	});

	const price = $derived.by(() => {
		if (kind === 'turn_down') return null;
		if (kind === 'pay' && partlyPaid(c) && c.open_cents !== null)
			return t('pay.of', {
				open: money(c.open_cents, currency),
				price: money(amount(c), currency)
			});
		if (!several) return amount(c) === null ? null : money(amount(c), currency);
		const all = step.commissions.map((x) => x.quote_cents).filter((x) => x !== null);
		if (all.length === 0) return null;
		const [from, to] = [Math.min(...all), Math.max(...all)];
		return from === to
			? money(from, currency)
			: t('step.range', { from: money(from, currency), to: money(to, currency) });
	});

	/** Whom to reach for this step: only when the next move is a call. */
	const contact = $derived(
		(kind === 'ask' || kind === 'chase' || kind === 'make_appointment' || kind === 'pay') &&
			!several
			? c.contractor
			: null
	);

	function start() {
		if (several && kind === 'turn_down') void runner.run(() => turnDown(store, step.commissions));
		else if (several) comparing = !comparing;
		else runner.start(kind);
	}
	const label = $derived.by(() => {
		if (several && kind !== 'turn_down') return t('do.compare');
		if (kind === 'chase') return t('do.wait_quote');
		if (kind === 'running') return t('do.confirm_done');
		if (kind === 'pay' && partlyPaid(c)) return t('do.payRest');
		return kind === 'appointment' ? null : t(`do.${kind}`);
	});
</script>

<div class="px-3.5 py-3 sm:px-4 {waits ? '' : 'sm:py-3.5'}">
	<div class="flex items-start gap-3">
		<span
			class="mt-px flex size-8 shrink-0 items-center justify-center rounded-lg {waits
				? 'bg-sunken text-muted'
				: 'bg-accent-soft text-accent-text'}"
		>
			<Icon size={16} strokeWidth={2} aria-hidden="true" />
		</span>
		<div class="flex min-w-0 flex-1 flex-wrap items-start gap-x-4 gap-y-2.5">
			<div class="min-w-0 flex-1 basis-56">
				<h3 class="leading-5 font-semibold [overflow-wrap:anywhere] text-fg">{headline}</h3>
				<p class="mt-0.5 flex min-w-0 flex-wrap items-center gap-x-3 text-[0.8125rem] text-muted">
					{#if c.title && c.title !== step.task.title}
						<span class="[overflow-wrap:anywhere]">{c.title}</span>
					{/if}
					<a
						href={taskPanel.href(step.task.ref)}
						class="inline-flex min-w-0 items-center gap-1.5 hover:text-accent-text"
					>
						<PriorityIcon priority={step.priority} />
						<TaskRef ref={step.task.ref} />
						<span class="min-w-0"><TaskTitle task={step.task} parentClass="" /></span>
					</a>
				</p>
				{#if price || c.appointment_start || kind === 'wait_quote' || kind === 'chase' || step.waiting > 0}
					<p class="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[0.8125rem] text-muted">
						{#if price}<span class="font-semibold text-fg tabular">{price}</span>{/if}
						{#if (kind === 'running' || kind === 'confirm_done') && c.appointment_start}
							<span>{formatPeriod(c.appointment_start, c.appointment_end)}</span>
						{/if}
						{#if kind === 'wait_quote' || kind === 'chase'}
							<span class={kind === 'chase' ? 'text-warning-text' : ''}>
								{t('quiet', { count: Math.max(...step.commissions.map(quietDays)) })}
							</span>
						{/if}
						{#if step.waiting > 0}<span>{t('step.waiting', { count: step.waiting })}</span>{/if}
					</p>
				{/if}
				{#if contact}<ContactLinks contractor={contact} class="mt-1.5" short />{/if}
			</div>
			{#if canEdit && label && !runner.asking}
				<div class="flex flex-wrap gap-2">
					{#if kind === 'make_appointment'}
						<!-- Came without an appointment, and it is done. -->
						<Button size="sm" variant="ghost" onclick={() => runner.start('confirm_done')}>
							{t('do.confirm_done')}
						</Button>
					{/if}
					<Button
						size="sm"
						variant={waits ? 'ghost' : 'secondary'}
						loading={runner.busy}
						aria-expanded={several && kind !== 'turn_down' ? comparing : undefined}
						onclick={start}
					>
						{label}
					</Button>
				</div>
			{:else if several && kind !== 'turn_down' && !canEdit}
				<Button size="sm" aria-expanded={comparing} onclick={() => (comparing = !comparing)}>
					{t('do.compare')}
				</Button>
			{/if}
		</div>
	</div>
	{#if runner.asking}<div class="mt-3"><StepQuestion step={runner} {currency} /></div>{/if}
	{#if comparing && several}
		<div class="mt-3 animate-fade-in rounded-xl bg-sunken/60 p-2.5">
			<OfferCompare offers={step.commissions} {store} {currency} {canEdit} />
		</div>
	{/if}
</div>

<Dialog bind:open={editing} title={titleOf(c)}>
	<CommissionForm
		taskId={c.task_id}
		initial={draftOf(c)}
		contractor={c.contractor}
		hasPayments={c.payments.length > 0}
		{currency}
		focus="who"
		editing
		onsave={async (d) => {
			await store.update(c, changes(c, d));
			editing = false;
		}}
		oncancel={() => (editing = false)}
	/>
</Dialog>
