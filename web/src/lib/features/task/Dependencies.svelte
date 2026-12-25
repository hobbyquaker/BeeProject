<script lang="ts">
	/** What this task waits for, what decides whether it is needed, and what waits for it. */
	import { Plus, X } from '@lucide/svelte';
	import {
		api,
		isApiError,
		isRestricted,
		type Id,
		type TaskLink,
		type TaskSummary
	} from '$lib/api';
	import { Button, IconButton, Popover } from '$lib/components/ui';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import OnlyIf from './OnlyIf.svelte';
	import Section from './Section.svelte';
	import TaskPicker from './TaskPicker.svelte';
	import TaskRow from './TaskRow.svelte';

	type Side = 'blockedBy' | 'blocks';

	let { taskId }: { taskId: Id } = $props();
	const panel = usePanel();
	const detail = $derived(panel.detail);

	const open = $state({ blockedBy: false, blocks: false });
	let error = $state<string | null>(null);
	let busy = $state(false);
	$effect(() => {
		if (!open.blockedBy && !open.blocks) error = null;
	});

	const sides = $derived([
		{ side: 'blockedBy' as Side, title: t('deps.blockedBy'), list: detail.blockedBy },
		{ side: 'blocks' as Side, title: t('deps.blocks'), list: detail.blocks }
	]);
	const linked = $derived(
		new Set([taskId, ...detail.blockedBy.map((x) => x.id), ...detail.blocks.map((x) => x.id)])
	);

	async function add(side: Side, other: TaskSummary) {
		busy = true;
		error = null;
		const done = await detail.change(
			() =>
				side === 'blockedBy'
					? api.tasks.addDependency(taskId, other.id)
					: api.tasks.addDependency(other.id, taskId),
			{
				// Told where it happened: the picker stays open for another choice.
				onerror: (e) => {
					error = isApiError(e, 'dependency_cycle')
						? t('deps.cycle', { ref: other.ref })
						: isApiError(e, 'forbidden')
							? t('deps.forbidden', { ref: other.ref })
							: errorMessage(e);
					return true;
				}
			}
		);
		busy = false;
		if (done) open[side] = false;
	}
	function remove(side: Side, other: TaskLink) {
		void detail.change(() =>
			side === 'blockedBy'
				? api.tasks.removeDependency(taskId, other.id)
				: api.tasks.removeDependency(other.id, taskId)
		);
	}
</script>

<Section
	id="dependencies"
	title={t('deps.title')}
	count={detail.blockedBy.length + detail.blocks.length + detail.options.length}
>
	<div class="flex flex-col gap-4">
		{#each sides as { side, title, list } (side)}
			{#if list.length || panel.canEdit}
				<div>
					<div class="mb-1 flex min-h-7 items-center justify-between gap-2">
						<h4 class="text-[0.8125rem] text-muted">{title}</h4>
						{#if panel.canEdit}
							<Popover
								bind:open={open[side]}
								align="end"
								label={t(side === 'blockedBy' ? 'deps.pickBlockedBy' : 'deps.pickBlocks')}
							>
								{#snippet trigger(props)}
									<Button
										{...props}
										size="sm"
										variant="ghost"
										icon={Plus}
										aria-label={t(side === 'blockedBy' ? 'deps.addBlockedBy' : 'deps.addBlocks')}
									>
										{t('deps.addShort')}
									</Button>
								{/snippet}
								<TaskPicker
									label={t(side === 'blockedBy' ? 'deps.pickBlockedBy' : 'deps.pickBlocks')}
									filter={(x) => !linked.has(x.id)}
									{error}
									{busy}
									onpick={(x) => void add(side, x)}
								/>
							</Popover>
						{/if}
					</div>
					{#if list.length}
						<ul class="divide-y divide-line overflow-hidden rounded-lg border border-line">
							{#each list as other (other.id)}
								<li>
									<TaskRow task={other}>
										{#snippet after()}
											{#if panel.canEdit && !(side === 'blocks' && isRestricted(other))}
												<IconButton
													icon={X}
													size="sm"
													label={t('deps.remove', { ref: other.ref })}
													class="bg-raised opacity-0 shadow-xs group-hover/row:opacity-100 focus-visible:opacity-100 touch:-mr-2 touch:bg-transparent touch:opacity-100 touch:shadow-none"
													onclick={() => remove(side, other)}
												/>
											{/if}
										{/snippet}
									</TaskRow>
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			{/if}
			{#if side === 'blockedBy'}<OnlyIf {taskId} />{/if}
		{/each}
	</div>
</Section>
