<script lang="ts">
	/** "Only needed if …": the options of decisions this task depends on (D-46). */
	import { Check, CircleHelp, Lock, Minus, Plus, X } from '@lucide/svelte';
	import { api, isApiError, isRestricted, type Id } from '$lib/api';
	import { Button, IconButton, Popover } from '$lib/components/ui';
	import { groupOptions, questionOf } from '$lib/features/decisions/need';
	import OptionPicker from '$lib/features/decisions/OptionPicker.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';

	let { taskId }: { taskId: Id } = $props();
	const panel = usePanel();
	const detail = $derived(panel.detail);
	const groups = $derived(groupOptions(detail.options));
	const taken = $derived(new Set(detail.options.map((o) => o.option_id)));

	let open = $state(false);
	let busy = $state(false);
	let error = $state<string | null>(null);
	$effect(() => {
		if (!open) error = null;
	});

	async function add(optionId: Id) {
		busy = true;
		error = null;
		const done = await detail.change(() => api.tasks.addOption(taskId, optionId), {
			onerror: (e) => {
				error = isApiError(e, 'dependency_cycle') ? t('deps.ownDecision') : errorMessage(e);
				return true;
			}
		});
		busy = false;
		if (done) open = false;
	}
</script>

{#if groups.length || panel.canEdit}
	<div data-only-if>
		<div class="mb-1 flex min-h-7 items-center justify-between gap-2">
			<h4 class="text-[0.8125rem] text-muted">{t('deps.onlyIf')}</h4>
			{#if panel.canEdit}
				<Popover bind:open align="end" label={t('deps.addOnlyIf')}>
					{#snippet trigger(props)}
						<Button
							{...props}
							size="sm"
							variant="ghost"
							icon={Plus}
							aria-label={t('deps.addOnlyIf')}
						>
							{t('deps.addShort')}
						</Button>
					{/snippet}
					<OptionPicker
						projectId={currentProject.id ?? 0}
						{taskId}
						{taken}
						{error}
						{busy}
						onpick={(id) => void add(id)}
					/>
				</Popover>
			{/if}
		</div>
		{#if groups.length}
			<ul class="divide-y divide-line overflow-hidden rounded-lg border border-line">
				{#each groups as g (g.decisionId)}
					{const hidden = $derived(isRestricted(g.first.task))}
					<li class="relative flex items-start gap-2.5 px-3 py-2">
						{#if hidden}
							<Lock size={14} class="mt-[0.2rem] shrink-0 text-subtle" aria-hidden="true" />
						{:else if g.state === 'open'}
							<CircleHelp size={15} class="mt-0.5 shrink-0 text-accent-text" aria-hidden="true" />
						{:else if g.state === 'chosen'}
							<Check
								size={15}
								strokeWidth={2.6}
								class="mt-0.5 shrink-0 text-success-text"
								aria-hidden="true"
							/>
						{:else}
							<Minus size={15} class="mt-0.5 shrink-0 text-subtle" aria-hidden="true" />
						{/if}
						<div class="min-w-0 flex-1">
							<p class="text-sm leading-5 [overflow-wrap:anywhere]">
								{#if hidden}
									<span class="text-muted">
										{questionOf({ question: null, ref: g.first.task.ref })}
									</span>
								{:else}
									<a
										href={panel.href(g.first.task.ref, 'decisions')}
										class="text-fg hover:underline"
									>
										{g.first.question}
									</a>
								{/if}
								<span class="text-xs text-muted">
									· {g.state === 'open'
										? t('deps.optionOpen')
										: g.state === 'chosen'
											? t('deps.optionChosen')
											: g.first.chosen
												? t('deps.optionLost', { chosen: g.first.chosen })
												: t('deps.optionLostElsewhere')}
								</span>
							</p>
							<ul class="mt-1 flex flex-wrap items-center gap-1.5 text-[0.8125rem]">
								{#each g.options as o, i (o.option_id)}
									<li class="flex max-w-full items-center gap-1.5">
										{#if i > 0}<span class="text-xs text-muted">{t('deps.or')}</span>{/if}
										<span
											class="inline-flex min-h-6 max-w-full min-w-0 items-center gap-1 rounded-md border pl-2 {panel.canEdit
												? 'pr-0.5'
												: 'pr-2'} {o.state === 'chosen'
												? 'border-success/40 bg-success-soft text-success-text'
												: o.state === 'open'
													? 'border-dashed border-line-strong text-fg'
													: 'border-line text-muted line-through decoration-line-strong'}"
										>
											<span class="min-w-0 truncate">{o.option ?? '…'}</span>
											{#if panel.canEdit}
												<IconButton
													icon={X}
													size="sm"
													label={t('deps.removeOption', { option: o.option ?? '…' })}
													class="size-5! touch:size-9!"
													onclick={() =>
														void detail.change(() => api.tasks.removeOption(taskId, o.option_id))}
												/>
											{/if}
										</span>
									</li>
								{/each}
							</ul>
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
{/if}
