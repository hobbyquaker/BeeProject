<script lang="ts">
	/** In the desktop shell on a phone: the way back to the phone layout. */
	import { Smartphone } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { IconButton } from '$lib/components/ui';
	import { sameInBoth, toPhone } from './layout';
	import { t } from './messages';
	import { phone } from './phone.svelte';
</script>

{#if phone.fits}
	<IconButton
		icon={Smartphone}
		label={t('more.toPhone')}
		tooltip={false}
		onclick={() => {
			phone.desktopChosen = false;
			// The wiki stays where it is and only gets the other frame.
			if (!sameInBoth(page.url.pathname)) void goto(toPhone(page.url) ?? '/m');
		}}
	/>
{/if}
