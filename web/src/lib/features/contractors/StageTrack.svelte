<script lang="ts">
	/**
	 * How far a booking is, as a line of five stages. For people who may edit, every stage is a
	 * button that sets it; in a narrow place only the current stage is written out.
	 */
	import { Check } from '@lucide/svelte';
	import type { Commission, CommissionState } from '$lib/api';
	import { t as core } from '$lib/i18n/index.svelte';
	import { titleOf } from './format';
	import { t } from './messages';

	interface Props {
		commission: Commission;
		canEdit: boolean;
		onpick: (state: CommissionState) => void;
	}
	let { commission: c, canEdit, onpick }: Props = $props();

	const STAGES = ['planned', 'requested', 'quoted', 'commissioned', 'done'] as const;
	const at = $derived(STAGES.indexOf(c.state as (typeof STAGES)[number]));
</script>

{#snippet dot(i: number)}
	<span
		class="flex size-5 items-center justify-center rounded-full border-2 transition-colors duration-200
		{i < at || (i === at && c.state === 'done')
			? 'border-accent bg-accent text-on-accent'
			: i === at
				? 'border-accent bg-surface ring-3 ring-accent/20'
				: 'border-line-strong bg-surface group-hover/stage:border-muted'}"
	>
		{#if i < at || (i === at && c.state === 'done')}
			<Check size={11} strokeWidth={3.4} aria-hidden="true" />
		{:else if i === at}
			<span class="size-1.5 rounded-full bg-accent"></span>
		{/if}
	</span>
	<span
		class="mt-1 text-[0.6875rem] leading-4 whitespace-nowrap transition-colors
		{i === at ? 'font-semibold text-fg' : 'text-muted group-hover/stage:text-fg @max-xs:sr-only'}"
	>
		{t(`stage.${STAGES[i]}`)}
	</span>
{/snippet}

<div class="@container max-w-2xl">
	<ol class="grid grid-cols-5" aria-label={t('stage.label', { title: titleOf(c) })}>
		{#each STAGES as stage, i (stage)}
			<li class="relative" aria-current={i === at ? 'step' : undefined}>
				{#if i > 0}
					<span
						class="absolute top-[0.5625rem] right-[calc(50%+0.8125rem)] left-[calc(-50%+0.8125rem)] h-0.5 rounded-full transition-colors duration-200 {i <=
						at
							? 'bg-accent'
							: 'bg-line'}"
						aria-hidden="true"
					></span>
				{/if}
				{#if canEdit && i !== at}
					<button
						type="button"
						class="group/stage relative flex w-full flex-col items-center rounded-md touch:-my-2 touch:py-2"
						title={t('stage.set', { state: core(`commissionState.${stage}`) })}
						onclick={() => onpick(stage)}
					>
						{@render dot(i)}
					</button>
				{:else}
					<span class="flex flex-col items-center">{@render dot(i)}</span>
				{/if}
			</li>
		{/each}
	</ol>
</div>
