<script lang="ts">
	/**
	 * Above the description: the decision the task waits for, or why it is not needed and what can be
	 * done about that. It is never deleted or moved by itself (D-46).
	 */
	import { CircleHelp, Trash2 } from '@lucide/svelte';
	import { api, type Task } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import { groupOptions, notNeededText, waitText } from '$lib/features/decisions/need';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';

	let { task, onremove }: { task: Task; onremove: () => void } = $props();
	const panel = usePanel();
	const done = $derived(task.status_category === 'done');
	/** Its own dependencies that ruled it out; none when it is its parent's, or a decision nobody has to take. */
	const lost = $derived(
		groupOptions(panel.detail.options)
			.filter((g) => g.state === 'not_chosen')
			.flatMap((g) => g.options.map((o) => o.option_id))
	);
	let busy = $state(false);

	async function keep() {
		busy = true;
		await panel.detail.change(async () => {
			let last: Task | undefined;
			for (const id of lost) last = await api.tasks.removeOption(task.id, id);
			return last;
		});
		busy = false;
	}
</script>

{#if task.not_needed}
	{const why = $derived(task.not_needed)}
	<div
		role="status"
		class="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border border-dashed border-line-strong bg-sunken px-3 py-2 text-[0.8125rem] text-muted"
		data-not-needed-note
	>
		<p class="min-w-0 flex-1 basis-60 text-pretty [overflow-wrap:anywhere]">
			{#if why.question === null || why.ref === task.ref}
				{notNeededText(why)}
			{:else}
				<a href={panel.href(why.ref, 'decisions')} class="text-fg hover:underline">
					{notNeededText(why)}
				</a>
			{/if}
		</p>
		{#if panel.canEdit}
			<div class="-mx-1.5 flex flex-wrap gap-1.5">
				{#if lost.length}
					<Button size="sm" variant="ghost" loading={busy} onclick={() => void keep()}>
						{t('need.removeDependency')}
					</Button>
				{/if}
				<Button size="sm" variant="ghost" icon={Trash2} onclick={onremove}>
					{t('need.deleteTask')}
				</Button>
			</div>
		{/if}
	</div>
{:else if !done}
	{#each task.waiting_decisions as d (d.id)}
		<p
			class="flex items-start gap-2 rounded-lg bg-accent-soft px-3 py-2 text-[0.8125rem] text-accent-text"
			data-waits-decision
		>
			<CircleHelp size={15} class="mt-0.5 shrink-0" aria-hidden="true" />
			{#if d.question === null}
				{waitText(d)}
			{:else}
				<a
					href={panel.href(d.ref, 'decisions')}
					class="min-w-0 font-medium text-pretty [overflow-wrap:anywhere] hover:underline"
				>
					{waitText(d)}
				</a>
			{/if}
		</p>
	{/each}
{/if}
