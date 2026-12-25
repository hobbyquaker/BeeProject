<script lang="ts">
	/** The top of the phone's screen on one's own settings and the administration: where one is and the way back. */
	import { ArrowLeft } from '@lucide/svelte';
	import { IconButton } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';

	let { title, back }: { title: string; back: string } = $props();
</script>

<div class="flex h-14 items-center gap-1 pr-3 pl-2 lying:h-10 lying:pl-1">
	<IconButton
		icon={ArrowLeft}
		label={core('common.back')}
		tooltip={false}
		href={back}
		class="lying:size-10"
	/>
	<span class="truncate text-base font-semibold tracking-tight text-fg lying:text-sm">{title}</span>
</div>
