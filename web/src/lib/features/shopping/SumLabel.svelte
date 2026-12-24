<script lang="ts">
	/** A group's sum, with how many items it leaves out because they have no price. */
	import { formatMoney } from '$lib/i18n/index.svelte';
	import type { Sum } from './logic';
	import { t } from './messages';

	let { total, currency }: { total: Sum; currency: string } = $props();
</script>

{#if total.count > 0}
	<div class="shrink-0 text-right leading-5 whitespace-nowrap tabular">
		{#if total.unpriced < total.count}
			<span class="font-semibold text-fg">{formatMoney(total.cents, currency)}</span>
		{/if}
		{#if total.unpriced > 0}
			<span class="block text-xs text-muted">
				{t(total.unpriced < total.count ? 'plusUnpriced' : 'unpriced', { count: total.unpriced })}
			</span>
		{/if}
	</div>
{/if}
