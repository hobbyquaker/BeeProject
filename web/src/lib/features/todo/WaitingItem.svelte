<script lang="ts">
	/**
	 * A task that waits for somebody else: who comes when, or who was asked for a quote, and what is
	 * still left for oneself. It has no buttons to work it off. With only quotes requested nobody is
	 * at work, so it must not look settled.
	 */
	import { CalendarPlus, CircleHelp, Handshake, Hourglass, ShoppingCart } from '@lucide/svelte';
	import type { TodoWaiting } from '$lib/api';
	import { Assignees } from '$lib/components/ui';
	import type { IconComponent } from '$lib/components/ui';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { formatPeriod } from '$lib/features/contractors/format';
	import { providerMoment, waitingText } from '$lib/features/contractors/provider';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { projectOf } from '$lib/stores/allProjects.svelte';
	import { taskPanel, type TaskSection } from '$lib/stores/taskPanel.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { ownBits, type OwnBit } from './logic';
	import { t } from './messages';

	let { entry }: { entry: TodoWaiting } = $props();
	const task = $derived(entry.task);
	const c = $derived(entry.commission);
	const booked = $derived(c.state === 'commissioned');
	const Icon = $derived(booked ? Handshake : Hourglass);

	const BITS: Record<OwnBit, { icon: IconComponent; section: TaskSection }> = {
		appointment: { icon: CalendarPlus, section: 'commissions' },
		decision: { icon: CircleHelp, section: 'decisions' },
		shopping: { icon: ShoppingCart, section: 'shopping' }
	};
	function textOf(bit: OwnBit): string {
		switch (bit) {
			case 'appointment':
				return t('waiting.appointment');
			case 'decision':
				return t('hint.decision');
			case 'shopping':
				return t('hint.shopping', { count: task.shopping_open_count });
		}
	}
	const bits = $derived(ownBits(entry));

	/** Beside who is coming; the days only while they are ahead, "until 23 Dec" says the rest. */
	const facts = $derived.by(() => {
		const out: string[] = [];
		if (booked && c.appointment_start && providerMoment(c) === 'ahead')
			out.push(formatPeriod(c.appointment_start, c.appointment_end));
		if (entry.unblocks_count > 0)
			out.push(t(booked ? 'waiting.unblocks' : 'waiting.others', { count: entry.unblocks_count }));
		if (c.open_cents)
			out.push(
				t('waiting.money', {
					money: formatMoney(c.open_cents, projectOf(task.project_id)?.currency ?? 'EUR', {
						whole: true
					})
				})
			);
		return out;
	});
</script>

<article
	class="relative flex items-start gap-3 rounded-xl border border-line bg-surface/60 py-3 pr-3 pl-3.5 transition-colors duration-200 hover:border-line-strong hover:bg-surface sm:pl-4"
>
	<span
		class="-ml-0.5 flex h-7 min-w-7 shrink-0 items-center justify-center rounded-lg {booked
			? 'bg-success-soft text-success-text'
			: 'bg-sunken text-muted'}"
	>
		<Icon size={15} strokeWidth={2} aria-hidden="true" />
	</span>
	<div class="min-w-0 flex-1">
		<div class="flex items-start gap-2">
			<h3 class="min-w-0 text-sm leading-5 font-medium text-pretty">
				<a
					href={taskPanel.href(task.ref)}
					data-todo-link
					class="text-fg outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:outline-2 focus-visible:after:outline-offset-2 focus-visible:after:outline-ring"
				>
					<TaskTitle {task} parent={entry.parent} wrap parentClass="text-muted font-normal" />
				</a>
			</h3>
			<TaskMark {task} class="relative z-10 mt-0.5 ml-auto shrink-0 pl-2" />
		</div>
		<p class="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[0.8125rem] leading-5 text-muted">
			<a
				href={taskPanel.href(task.ref, 'commissions')}
				title={t('waiting.booking')}
				class="relative z-10 rounded-xs font-medium text-fg/85 underline decoration-current/30 underline-offset-2 hover:decoration-current"
			>
				{waitingText(c, entry.requested_count)}
			</a>
			{#each facts as fact (fact)}
				<span aria-hidden="true" class="text-subtle">·</span>
				<span class="tabular">{fact}</span>
			{/each}
		</p>
		{#if bits.length > 0}
			<div class="mt-2 flex flex-wrap items-center gap-1.5">
				<span class="mr-0.5 text-xs text-muted">{t('waiting.own')}</span>
				{#each bits as bit (bit)}
					{const BitIcon = $derived(BITS[bit].icon)}
					<a
						href={taskPanel.href(task.ref, BITS[bit].section)}
						class="relative z-10 inline-flex h-6 max-w-full min-w-0 items-center gap-1.5 rounded-md border border-line bg-surface px-2 text-xs text-fg transition-colors hover:border-line-strong hover:bg-raised hover:shadow-xs touch:h-9"
					>
						<BitIcon size={12} strokeWidth={2} class="shrink-0 text-muted" aria-hidden="true" />
						<span class="truncate">{textOf(bit)}</span>
					</a>
				{/each}
			</div>
		{/if}
	</div>
	{#if task.assignees.length}
		<span class="relative z-10 flex h-7 min-w-7 shrink-0 items-center justify-center self-center">
			<Assignees users={task.assignees} tooltip />
		</span>
	{/if}
</article>
