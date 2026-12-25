<script lang="ts">
	/** The word on a task that is not needed, with the reason to point at. */
	import { Tooltip } from '$lib/components/ui';
	import type { NotNeeded } from '$lib/api';
	import { t } from './messages';
	import { notNeededText } from './need';

	let {
		reason,
		tip = true,
		class: className = ''
	}: { reason: NotNeeded; tip?: boolean; class?: string } = $props();
</script>

<Tooltip text={notNeededText(reason)} disabled={!tip}>
	<span
		class="inline-flex h-5 shrink-0 items-center rounded-full border border-dashed border-line-strong px-1.5 text-[0.6875rem] font-semibold text-muted {className}"
		data-not-needed
	>
		{t('need.word')}
	</span>
</Tooltip>
