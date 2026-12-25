<script lang="ts">
	/** The dates that are coming: day, who, for what. */
	import type { CommissionOverview } from '$lib/api';
	import { Badge, Card, Countdown } from '$lib/components/ui';
	import { daysFromToday, i18n, parseDate } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { titleOf as taskTitle } from '$lib/features/task/title';
	import { clockOf, formatAppointment, severalDays } from './format';
	import { isBooked } from './logic';
	import { t } from './messages';

	let { appointments }: { appointments: CommissionOverview['appointments'] } = $props();

	const month = (date: string) =>
		new Intl.DateTimeFormat(i18n.tag, { month: 'short' }).format(parseDate(date)).replace('.', '');
	const weekday = (date: string) =>
		new Intl.DateTimeFormat(i18n.tag, { weekday: 'short' }).format(parseDate(date));
</script>

<section aria-labelledby="agenda">
	<h2 id="agenda" class="mb-3 text-[0.9375rem] font-semibold text-fg">{t('agenda.title')}</h2>
	<Card padding="none" class="overflow-hidden">
		{#if appointments.length === 0}
			<p class="px-4 py-4 text-[0.8125rem] text-muted">{t('agenda.none')}</p>
		{:else}
			<ol class="divide-y divide-line">
				{#each appointments as { commission: c, task } (c.id)}
					{const start = $derived(c.appointment_start ?? '')}
					<li>
						<a
							href={taskPanel.href(task.ref)}
							class="flex items-start gap-3 px-3.5 py-3 -outline-offset-2 transition-colors hover:bg-hover"
						>
							<time
								datetime={start}
								class="flex w-11 shrink-0 flex-col items-center rounded-lg border py-1 {isBooked(c)
									? 'border-line bg-canvas'
									: 'border-dashed border-line-strong'}"
							>
								<span class="text-[0.625rem] leading-3 font-medium text-muted">
									{weekday(start)}
								</span>
								<span class="text-lg leading-6 font-semibold text-fg tabular">
									{parseDate(start).getDate()}
								</span>
								<span class="text-[0.625rem] leading-3 text-muted">{month(start)}</span>
							</time>
							<div class="min-w-0 flex-1">
								<p class="truncate leading-5 font-medium text-fg">
									{c.contractor?.name ?? (c.title || taskTitle(task))}
								</p>
								{#if c.contractor}
									<p class="truncate text-[0.8125rem] text-muted">{c.title || taskTitle(task)}</p>
								{/if}
								<p class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted">
									{#if daysFromToday(start) < 0}
										<span class="font-medium text-accent-text">{t('agenda.now')}</span>
									{:else}
										<Countdown date={start} variant="text" />
									{/if}
									{#if severalDays(c)}
										<span>{formatAppointment(c)}</span>
									{:else if clockOf(c)}
										<span class="font-medium text-fg tabular">{clockOf(c)}</span>
									{/if}
									{#if !isBooked(c)}<Badge size="sm">{t('card.tentative')}</Badge>{/if}
								</p>
							</div>
						</a>
					</li>
				{/each}
			</ol>
		{/if}
	</Card>
</section>
