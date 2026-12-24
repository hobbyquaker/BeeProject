<script lang="ts">
	/** The answer to "what do I have to do about my service providers?", then what only takes time. */
	import { Card, EmptyState } from '$lib/components/ui';
	import type { Step } from './logic';
	import { t } from './messages';
	import StepRow from './StepRow.svelte';
	import type { CommissionData } from './store.svelte';

	interface Props {
		steps: { yours: Step[]; waiting: Step[] };
		store: CommissionData;
		currency: string;
		canEdit: boolean;
	}
	let { steps, store, currency, canEdit }: Props = $props();
</script>

<section aria-labelledby="next-steps">
	<h2 id="next-steps" class="mb-3 flex items-center gap-2 text-[0.9375rem] font-semibold text-fg">
		{t('next.title')}
		{#if steps.yours.length > 0}
			<span
				class="rounded-full bg-accent-soft px-1.5 text-xs leading-5 font-semibold text-accent-text tabular"
			>
				{steps.yours.length}
			</span>
		{/if}
	</h2>
	<Card padding="none" class="overflow-hidden">
		{#if steps.yours.length === 0}
			<EmptyState size="sm" title={t('next.none')} description={t('next.noneHint')} />
		{:else}
			<ul class="divide-y divide-line">
				{#each steps.yours as step (step.key)}
					<li><StepRow {step} {store} {currency} {canEdit} /></li>
				{/each}
			</ul>
		{/if}
		{#if steps.waiting.length > 0}
			<h3
				class="border-y border-line bg-sunken/60 px-3.5 py-1.5 text-xs font-medium text-muted sm:px-4"
			>
				{t('next.waiting')}
			</h3>
			<ul class="divide-y divide-line">
				{#each steps.waiting as step (step.key)}
					<li><StepRow {step} {store} {currency} {canEdit} /></li>
				{/each}
			</ul>
		{/if}
	</Card>
</section>
