<script lang="ts">
	/** The top of the phone's screen on the settings page: where one is and the way back. */
	import { ArrowLeft } from '@lucide/svelte';
	import { IconButton } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { t } from './messages';

	let { back }: { back: string } = $props();
</script>

<div class="flex h-14 items-center gap-1 pr-3 pl-2">
	<IconButton icon={ArrowLeft} label={core('common.back')} tooltip={false} href={back} />
	<span class="truncate text-base font-semibold tracking-tight text-fg">{t('title')}</span>
</div>
