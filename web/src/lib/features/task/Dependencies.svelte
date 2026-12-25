<script lang="ts">
	/**
	 * What this task waits for (tasks and decisions), what decides whether it is needed, and what waits
	 * for it. What is not there yet is made right here, from one line.
	 */
	import { Plus, X } from '@lucide/svelte';
	import {
		api,
		isApiError,
		isRestricted,
		type Id,
		type Task,
		type TaskLink,
		type TaskSummary
	} from '$lib/api';
	import { Button, IconButton, Popover } from '$lib/components/ui';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import OnlyIf from './OnlyIf.svelte';
	import Section from './Section.svelte';
	import TaskPicker from './TaskPicker.svelte';
	import TaskRow from './TaskRow.svelte';
	import WaitsForDecision from './WaitsForDecision.svelte';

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

	const waited = $derived(new Set(detail.decisions.map((d) => d.decision_id)));
	/** The decision that was just made here: its row asks for the options. */
	let fresh = $state<Id | null>(null);
	/** The focus goes to that row instead of back to "Add". */
	let handOver = false;
	function onCloseAutoFocus(e: Event) {
		if (handOver) e.preventDefault();
		handOver = false;
	}

	/** Run a change from a picker. What goes wrong is told there, and it stays open for another choice. */
	async function run<T>(side: Side, change: () => Promise<T>, other?: TaskSummary) {
		if (busy) return undefined;
		busy = true;
		error = null;
		const done = await detail.change(change, {
			onerror: (e) => {
				error =
					other && isApiError(e, 'dependency_cycle')
						? t('deps.cycle', { ref: other.ref })
						: other && isApiError(e, 'forbidden')
							? t('deps.forbidden', { ref: other.ref })
							: errorMessage(e);
				return true;
			}
		});
		busy = false;
		if (done) open[side] = false;
		return done;
	}
	const link = (side: Side, other: Id) =>
		side === 'blockedBy'
			? api.tasks.addDependency(taskId, other)
			: api.tasks.addDependency(other, taskId);
	const add = (side: Side, other: TaskSummary) => run(side, () => link(side, other.id), other);

	/** Made, but not linked yet: trying again after an error does not make it twice. */
	let made: { title: string; task: Task } | null = null;
	/** The new task stands beside this one: a subtask of the same task, if this one is a subtask. */
	const create = (side: Side, title: string) =>
		run(side, async () => {
			const task = detail.task!;
			if (made?.title !== title)
				made = {
					title,
					task: await api.tasks.create(task.project_id, {
						title,
						parent_id: task.parent_id ?? undefined
					})
				};
			tasks.setDetail(made.task);
			const linked = await link(side, made.task.id);
			made = null;
			return linked;
		});
	async function ask(question: string) {
		const decision = await run('blockedBy', async () => {
			const d = await api.decisions.create(taskId, { question, task_waits: true });
			handOver = true;
			return d;
		});
		if (decision) fresh = decision.id;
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
	count={detail.blockedBy.length +
		detail.blocks.length +
		detail.options.length +
		detail.decisions.length}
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
								{onCloseAutoFocus}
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
									oncreate={(title) => void create(side, title)}
									decisions={side === 'blocks' || !detail.task
										? undefined
										: {
												projectId: detail.task.project_id,
												filter: (e) => !waited.has(e.decision.id),
												onpick: (e) =>
													void run(side, () => api.tasks.addDecision(taskId, e.decision.id)),
												oncreate: (question) => void ask(question)
											}}
								/>
							</Popover>
						{/if}
					</div>
					{const decisions = $derived(side === 'blockedBy' ? detail.decisions : [])}
					{#if list.length + decisions.length}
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
							{#each decisions as d (d.decision_id)}
								<li>
									<WaitsForDecision
										{taskId}
										dependency={d}
										asking={d.decision_id === fresh}
										onasked={() => (fresh = null)}
									/>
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
