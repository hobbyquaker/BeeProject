<script lang="ts">
	/**
	 * What a phone needs from the whole app, whichever layout is shown. Mounted once by the app
	 * layout: sends pages to the layout that fits the device, picks up a new version after a deploy,
	 * and keeps sheets above the on-screen keyboard.
	 */
	import { RefreshCw } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page, updated } from '$app/state';
	import { Button } from '$lib/components/ui';
	import { onWake, watchKeyboard } from './device.svelte';
	import { layoutRedirect } from './layout';
	import { t } from './messages';
	import { phone } from './phone.svelte';

	// A link is sent to the right layout before it opens, so the frame stays where it is.
	beforeNavigate((nav) => {
		const to = nav.to?.url;
		if (!to || nav.willUnload || to.origin !== location.origin) return;
		// The page that is open was made by an older version: load the next one from the server.
		if (updated.current && to.pathname !== page.url.pathname) {
			nav.cancel();
			location.assign(layoutRedirect(to, phone.wanted) ?? to.href);
			return;
		}
		if (nav.type === 'popstate') return;
		const target = layoutRedirect(to, phone.wanted);
		if (!target) return;
		nav.cancel();
		void goto(target);
	});

	// The first page, and what "back" leads to. The app layout shows
	// nothing meanwhile.
	$effect(() => {
		const target = phone.elsewhere(page.url);
		if (target) void goto(target, { replace: true });
	});

	onMount(() => {
		const off = [
			watchKeyboard(),
			// An installed app is not reloaded for days, only woken up.
			onWake(() => void updated.check().catch(() => {}))
		];
		return () => {
			for (const f of off) f();
		};
	});
</script>

{#if updated.current}
	<div
		class="fixed inset-x-0 top-[calc(var(--safe-top)+0.5rem)] z-[80] flex justify-center px-4"
		role="status"
	>
		<div
			class="flex animate-pop-in items-center gap-3 rounded-full border border-line bg-raised py-1 pr-1 pl-4 text-sm font-medium text-fg shadow-lg"
		>
			{t('update.ready')}
			<Button
				size="sm"
				variant="primary"
				icon={RefreshCw}
				class="!rounded-full"
				onclick={() => location.reload()}
			>
				{t('update.reload')}
			</Button>
		</div>
	</div>
{/if}
