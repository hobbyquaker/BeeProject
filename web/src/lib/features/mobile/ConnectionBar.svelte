<script lang="ts">
	/**
	 * Says so when the server cannot be reached: nobody should believe that a change was saved. Only
	 * the shopping list goes on without a connection, and says that instead. After a start without one
	 * the page itself says so (NoConnection).
	 */
	import { WifiOff } from '@lucide/svelte';
	import { page } from '$app/state';
	import OfflineLine from '$lib/features/shopping/OfflineLine.svelte';
	import { ticks, worksOffline } from '$lib/features/shopping/ticks.svelte';
	import { connection } from '$lib/stores/connection.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { t } from './messages';
</script>

{#if worksOffline(page.url.pathname)}
	{#if connection.down || ticks.waiting}<OfflineLine />{/if}
{:else if connection.down && !session.restored}
	<div
		class="flex animate-fade-in items-center gap-3 bg-warning-soft px-4 py-2 text-warning-text"
		role="alert"
	>
		<WifiOff size={18} class="shrink-0" aria-hidden="true" />
		<p class="min-w-0 text-[0.8125rem] leading-snug">
			<strong class="font-semibold">{t('net.offline')}.</strong>
			{t('net.offlineHint')}
		</p>
	</div>
{/if}
