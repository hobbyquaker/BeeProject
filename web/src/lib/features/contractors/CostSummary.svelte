<script lang="ts">
	/**
	 * What the project costs, from shopping lists and bookings: the sum, then how much of it is
	 * spent, committed and only planned. Every part leads to where it comes from.
	 */
	import { Coins } from '@lucide/svelte';
	import type { ProjectCosts } from '$lib/api';
	import { projectHref } from '$lib/components/shell';
	import { Tooltip } from '$lib/components/ui';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { money as format } from './format';
	import { totalCosts } from './logic';
	import { t } from './messages';

	let { costs }: { costs: ProjectCosts } = $props();

	const money = (cents: number) => format(cents, costs.currency);
	const total = $derived(totalCosts(costs));
	const shopping = $derived(projectHref(currentProject.key ?? '', 'shopping'));
	const here = $derived(projectHref(currentProject.key ?? '', 'contractors'));
	const cells = $derived([
		{
			id: 'spent' as const,
			cents: costs.spent_cents,
			materials: costs.materials.bought_cents,
			providers: costs.contractors.paid_cents,
			shop: '?state=bought',
			stage: '',
			dot: 'bg-success'
		},
		{
			id: 'committed' as const,
			cents: costs.committed_cents,
			materials: costs.materials.ordered_cents,
			providers: costs.contractors.commissioned_cents + costs.contractors.done_unpaid_cents,
			shop: '?state=ordered',
			stage: '?stage=booked',
			dot: 'bg-info'
		},
		{
			id: 'planned' as const,
			cents: costs.planned_cents,
			materials: costs.materials.open_cents,
			providers: costs.contractors.quoted_cents,
			shop: '',
			stage: '?stage=open',
			dot: 'bg-accent'
		}
	]);
</script>

{#snippet part(label: string, cents: number, href: string)}
	<a
		{href}
		class="relative flex justify-between gap-2 rounded-xs text-xs text-muted transition-colors before:absolute before:-inset-y-0.5 hover:text-accent-text"
	>
		<span class="truncate">{label}</span>
		<span class="tabular">{money(cents)}</span>
	</a>
{/snippet}

<div class="grid gap-3 px-4 sm:px-6 lg:grid-cols-[minmax(17rem,1fr)_2fr] lg:px-8">
	<div class="relative overflow-hidden rounded-xl bg-accent-soft p-4 sm:p-5">
		<Coins
			size={104}
			strokeWidth={1.25}
			class="pointer-events-none absolute -right-4 -bottom-5 text-accent-text opacity-15"
			aria-hidden="true"
		/>
		<p class="text-[0.8125rem] font-semibold text-accent-text">{t('cost.total')}</p>
		{#if total > 0}
			<p class="mt-1 text-3xl leading-9 font-semibold tracking-tight text-fg tabular">
				{money(total)}
			</p>
			<div
				class="relative mt-2.5 flex h-2 gap-0.5 overflow-hidden rounded-full"
				role="img"
				aria-label={t('cost.bar', {
					spent: money(costs.spent_cents),
					committed: money(costs.committed_cents),
					planned: money(costs.planned_cents)
				})}
			>
				{#each cells as c (c.id)}
					{#if c.cents > 0}
						<span class="min-w-1 {c.dot}" style:flex="{c.cents} 0 0"></span>
					{/if}
				{/each}
			</div>
		{:else}
			<p class="mt-2 text-lg font-semibold text-fg">{t('cost.none')}</p>
			<p class="mt-0.5 text-[0.8125rem] text-muted">{t('cost.noneHint')}</p>
		{/if}
	</div>
	<div
		class="grid grid-cols-3 gap-px overflow-hidden rounded-xl border border-line bg-line shadow-xs"
	>
		{#each cells as c (c.id)}
			<div class="flex min-w-0 flex-col justify-center bg-surface px-3 py-2.5 sm:px-4 sm:py-3">
				<Tooltip text={t(`cost.${c.id}Hint`)}>
					<span class="flex w-fit items-center gap-1.5 text-xs text-muted">
						<span class="size-1.5 shrink-0 rounded-full {c.dot}" aria-hidden="true"></span>
						{t(`cost.${c.id}`)}
					</span>
				</Tooltip>
				<span
					class="mt-0.5 text-[0.9375rem] leading-7 font-semibold tracking-tight text-fg tabular sm:text-lg"
				>
					{money(c.cents)}
				</span>
				<div class="mt-1 flex flex-col gap-0.5 max-sm:hidden">
					{@render part(t('cost.materials'), c.materials, shopping + c.shop)}
					{@render part(t('cost.providers'), c.providers, `${here}${c.stage}#bookings`)}
				</div>
			</div>
		{/each}
	</div>
</div>
