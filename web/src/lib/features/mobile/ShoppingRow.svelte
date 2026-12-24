<script lang="ts">
	/** One thing to buy. A tap anywhere puts it in the cart, another tap takes it out again. */
	import { Ellipsis, ExternalLink } from '@lucide/svelte';
	import VendorChip from '$lib/features/shopping/VendorChip.svelte';
	import { webUrl, type VendorEntry } from '$lib/features/shopping/logic';
	import { t as shopping } from '$lib/features/shopping/messages';
	import { formatMoney } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { titleOf } from '$lib/features/task/title';
	import { t } from './messages';
	import Tick from './Tick.svelte';

	interface Props {
		entry: VendorEntry;
		/** What the heading above does not say yet. */
		showTask: boolean;
		showVendor: boolean;
		ontick: () => void;
		onmore: () => void;
	}
	let { entry, showTask, showVendor, ontick, onmore }: Props = $props();
	const item = $derived(entry.item);
	const url = $derived(webUrl(item.url));
	const bought = $derived(item.state === 'bought');
	const canEdit = $derived(currentProject.canEdit);
</script>

<div class="relative flex items-stretch transition-colors {canEdit ? 'active:bg-hover' : ''}">
	{#if canEdit}
		<Tick
			class="after:absolute after:inset-y-0 after:left-0 after:w-[calc(100vw-6rem)]"
			ticked={bought}
			label={t('shop.tick', { name: item.name })}
			onclick={ontick}
		/>
	{/if}
	<div class="min-w-0 flex-1 py-3.5 {canEdit ? '' : 'pl-4'}">
		<p
			class="text-base leading-snug font-medium [overflow-wrap:anywhere] {bought
				? 'text-subtle line-through'
				: 'text-fg'}"
		>
			{#if item.quantity > 1}
				<span class="mr-0.5 font-semibold tabular {bought ? '' : 'text-accent-text'}">
					{item.quantity} ×
				</span>
			{/if}
			{item.name}
		</p>
		<div
			class="mt-1 flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[0.8125rem] text-muted empty:hidden"
		>
			{#if showVendor && (item.url || item.vendor)}
				<span class={item.url ? 'relative z-10' : ''}>
					<VendorChip vendor={item.vendor} url={item.url} />
				</span>
			{:else if url}
				<!-- The heading has named the shop. -->
				<a
					href={url}
					target="_blank"
					rel="noopener noreferrer"
					class="relative z-10 -my-1 inline-flex h-9 items-center gap-1 font-medium text-accent-text"
					aria-label={shopping('item.open', { vendor: item.vendor ?? t('shop.link') })}
				>
					{t('shop.article')}<ExternalLink size={13} strokeWidth={2.2} aria-hidden="true" />
				</a>
			{/if}
			{#if showTask}
				<span class="min-w-0 truncate">
					{t('shop.for', { title: titleOf(entry.task, undefined, { max: 32 }) })}
				</span>
			{/if}
			{#if !entry.next && !bought}<span class="text-subtle">{t('shop.later')}</span>{/if}
		</div>
	</div>
	<div class="flex shrink-0 items-start pt-3.5 pl-3 text-[0.9375rem] leading-snug tabular">
		{#if item.total_cents !== null}
			<span class={bought ? 'text-subtle' : 'font-medium text-fg'}>
				{formatMoney(item.total_cents, currentProject.currency)}
			</span>
		{/if}
	</div>
	<button
		type="button"
		class="relative z-10 flex w-12 shrink-0 items-start justify-center pt-3.5 text-subtle active:text-fg"
		aria-label={t('shop.more', { name: item.name })}
		onclick={onmore}
	>
		<Ellipsis size={20} aria-hidden="true" />
	</button>
</div>
