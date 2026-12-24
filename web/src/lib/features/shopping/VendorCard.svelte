<script lang="ts">
	/** Everything from one shop, for the actual trip or one order. */
	import { ExternalLink, Store } from '@lucide/svelte';
	import type { ShoppingItem } from '$lib/api';
	import { Button, Card, confirm, toast } from '$lib/components/ui';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { openTabs } from './browser';
	import ItemRow from './ItemRow.svelte';
	import { openLinks, sum, type Sum, type VendorGroup } from './logic';
	import { t } from './messages';
	import type { ProjectShopping } from './store.svelte';
	import SumLabel from './SumLabel.svelte';

	interface Props {
		group: VendorGroup;
		total: Sum;
		shop: ProjectShopping;
		onchange: (item: ShoppingItem) => void;
	}
	let { group, total, shop, onchange }: Props = $props();

	/** More tabs than this are asked about first. */
	const MANY = 8;
	const links = $derived(openLinks(group.entries.map((e) => e.item)));
	const next = $derived(
		sum(
			group.entries.filter((e) => e.next).map((e) => e.item),
			'open'
		)
	);

	async function openAll() {
		const urls = links;
		if (urls.length > MANY) {
			const ok = await confirm({
				title: t('vendor.manyTitle', { count: urls.length }),
				body: t('vendor.manyBody'),
				confirmLabel: t('vendor.manyConfirm')
			});
			if (!ok) return;
		}
		const blocked = openTabs(urls);
		if (blocked > 0)
			toast.info(t('vendor.popups', { count: blocked }), {
				description: t('vendor.popupsHint'),
				duration: 8000
			});
	}
</script>

<Card padding="none" class="overflow-hidden">
	<header class="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 py-3 sm:px-4">
		<span
			class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text"
		>
			<Store size={16} aria-hidden="true" />
		</span>
		<div class="min-w-0 flex-1">
			<h3 class="truncate leading-5 font-semibold text-fg">
				{group.vendor ?? t('filter.noVendor')}
			</h3>
			<p class="text-xs text-muted tabular">
				{t('items', { count: group.entries.length })}
				{#if next.cents > 0 && next.count < group.open.count}
					· {t('vendor.next', { money: formatMoney(next.cents, currentProject.currency) })}
				{/if}
			</p>
		</div>
		<SumLabel {total} currency={currentProject.currency} />
		{#if links.length > 0}
			<Button size="sm" icon={ExternalLink} onclick={openAll} class="max-sm:w-full">
				{t('vendor.openLinks', { count: links.length })}
			</Button>
		{/if}
	</header>
	<ul class="divide-y divide-line border-t border-line">
		{#each group.entries as entry (entry.item.id)}
			<li>
				<ItemRow
					item={entry.item}
					task={entry.task}
					later={!entry.next}
					{shop}
					{onchange}
					currency={currentProject.currency}
					canEdit={currentProject.canEdit}
				/>
			</li>
		{/each}
	</ul>
</Card>
