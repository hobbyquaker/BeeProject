<script lang="ts">
	/** Several offers for one job side by side: who, how much, when; and one of them is taken. */
	import type { Commission, Id } from '$lib/api';
	import OfferCard from './OfferCard.svelte';
	import { compare } from './logic';
	import { t } from './messages';
	import type { CommissionData } from './store.svelte';

	interface Props {
		offers: readonly Commission[];
		store: CommissionData;
		currency: string;
		canEdit: boolean;
		/** Plan another offer for the same job. */
		onanother?: (like: Commission) => void;
	}
	let { offers, store, currency, canEdit, onanother }: Props = $props();
	let editing = $state<Id | null>(null);
	const sorted = $derived(compare(offers));
</script>

<div class="@container">
	<ul
		class="grid gap-2.5 @md:grid-cols-2 {sorted.length > 2 ? '@xl:grid-cols-3' : ''}"
		aria-label={t('compare.title', { count: offers.length })}
	>
		{#each sorted as offer (offer.commission.id)}
			<li class="min-w-0 {editing === offer.commission.id ? 'col-span-full' : ''}">
				<OfferCard
					{offer}
					{store}
					{currency}
					{canEdit}
					onanother={onanother && (() => onanother(offer.commission))}
					bind:editing={
						() => editing === offer.commission.id,
						(on) => (editing = on ? offer.commission.id : null)
					}
				/>
			</li>
		{/each}
	</ul>
</div>
