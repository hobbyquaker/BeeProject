<script lang="ts">
	/** The bookings of the subtasks, read only: each leads to the subtask that has it. */
	import { CalendarDays, ChevronRight } from '@lucide/svelte';
	import type { Commission } from '$lib/api';
	import { StatusDot } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { appointmentText, headingOf, money } from './format';
	import { amount } from './logic';
	import { t } from './messages';
	import StateBadge from './StateBadge.svelte';

	interface Props {
		list: readonly Commission[];
		currency: string;
		href: (ref: string) => string;
	}
	let { list, currency, href }: Props = $props();
	const uid = $props.id();
</script>

<div>
	<h4 id={uid} class="mb-1.5 text-[0.8125rem] text-muted">{t('below.title')}</h4>
	<ul
		aria-labelledby={uid}
		class="divide-y divide-line overflow-hidden rounded-xl border border-line bg-surface"
	>
		{#each list as c (c.id)}
			{const sub = $derived(tasks.get(c.task_id))}
			{const rejected = $derived(c.state === 'rejected')}
			<li>
				<a
					href={sub ? href(sub.ref) : undefined}
					class="group/row flex items-center gap-3 px-3.5 py-2.5 -outline-offset-2 transition-colors hover:bg-hover sm:px-4"
				>
					<span class="min-w-0 flex-1">
						<span
							class="block leading-5 font-medium [overflow-wrap:anywhere] {rejected
								? 'text-subtle'
								: 'text-fg'}"
						>
							{headingOf(c)}
						</span>
						<span class="mt-0.5 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted">
							<StateBadge commission={c} />
							{#if c.appointment_start}
								<span class="inline-flex items-center gap-1 whitespace-nowrap">
									<CalendarDays size={12} aria-hidden="true" />
									{appointmentText(c)}
								</span>
							{/if}
							{#if sub}
								<span class="inline-flex min-w-0 items-center gap-1">
									<StatusDot
										category={sub.status_category}
										color={currentProject.status(sub.status_id)?.color}
										size={12}
									/>
									<span class="[overflow-wrap:anywhere]">{sub.title}</span>
								</span>
							{/if}
						</span>
					</span>
					{#if amount(c) !== null}
						<span
							class="shrink-0 font-medium tabular {rejected
								? 'text-subtle line-through'
								: 'text-fg'}"
						>
							{money(amount(c), currency)}
						</span>
					{/if}
					<ChevronRight
						size={16}
						class="shrink-0 text-subtle transition-colors group-hover/row:text-fg"
						aria-hidden="true"
					/>
				</a>
			</li>
		{/each}
	</ul>
</div>
