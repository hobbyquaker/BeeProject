<script lang="ts">
	/**
	 * Says so when the server cannot be reached. Working offline is not supported, and nobody should
	 * tick off a shopping list believing it was saved. A short hiccup is not worth a word.
	 */
	import { WifiOff } from '@lucide/svelte';
	import { live } from '$lib/stores/live.svelte';
	import { t } from './messages';

	const PATIENCE = 2500;
	let offline = $state(!navigator.onLine);
	let lost = $state(false);

	$effect(() => {
		if (live.status !== 'reconnecting' && live.status !== 'connecting') {
			lost = false;
			return;
		}
		const timer = setTimeout(() => (lost = true), PATIENCE);
		return () => clearTimeout(timer);
	});
</script>

<svelte:window
	onoffline={() => (offline = true)}
	ononline={() => {
		offline = false;
		live.wake();
	}}
/>

{#if offline || lost}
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
