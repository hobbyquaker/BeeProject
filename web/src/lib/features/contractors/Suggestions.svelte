<script lang="ts">
	/** The question that follows from a change of a booking (see `suggestions.svelte.ts`). */
	import { CalendarCheck, CircleCheckBig } from '@lucide/svelte';
	import type { Commission } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { formatPeriod } from './format';
	import { t } from './messages';
	import { finishTask, takeDates } from './moves.svelte';
	import { suggestions } from './suggestions.svelte';

	let { commission: c, class: className = '' }: { commission: Commission; class?: string } =
		$props();

	const task = $derived(tasks.get(c.task_id));
	const open = $derived(currentProject.canEdit ? suggestions.of(c, task) : null);
	let busy = $state(false);

	/** The dates the task has so far, when it has some. */
	const before = $derived.by(() => {
		const from = task?.planned_start_date ?? task?.due_date;
		return from ? formatPeriod(from, task?.due_date ?? null) : null;
	});

	async function accept() {
		if (!task || !open || busy) return;
		busy = true;
		const ok = await (open.kind === 'finish' ? finishTask(task) : takeDates(task, c));
		busy = false;
		if (ok) suggestions.drop(c.id);
	}
</script>

{#if open && task}
	{const Icon = $derived(open.kind === 'finish' ? CircleCheckBig : CalendarCheck)}
	<div
		role="status"
		class="flex animate-fade-in flex-wrap items-center gap-x-3 gap-y-2 bg-accent-soft px-3.5 py-2.5 text-[0.8125rem] sm:px-4 {className}"
	>
		<div class="flex min-w-0 flex-1 basis-60 gap-2 text-fg">
			<Icon size={16} class="mt-0.5 shrink-0 text-accent-text" aria-hidden="true" />
			<p class="[overflow-wrap:anywhere]">
				{#if open.kind === 'finish'}
					{c.contractor
						? t('suggest.finish', { who: c.contractor.name, title: task.title })
						: t('suggest.finishPlain', { title: task.title })}
				{:else}
					{t('suggest.dates', {
						date: formatPeriod(c.appointment_start!, c.appointment_end),
						title: task.title
					})}
					{#if before}<span class="text-muted">
							{t('suggest.datesBefore', { date: before })}
						</span>{/if}
				{/if}
			</p>
		</div>
		<div class="ml-auto flex gap-1.5">
			<Button size="sm" variant="ghost" onclick={() => suggestions.drop(c.id)}>
				{t(`suggest.${open.kind}No`)}
			</Button>
			<Button size="sm" variant="primary" loading={busy} onclick={accept}>
				{t(`suggest.${open.kind}Yes`)}
			</Button>
		</div>
	</div>
{/if}
