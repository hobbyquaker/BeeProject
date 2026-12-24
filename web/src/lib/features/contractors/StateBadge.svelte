<script lang="ts">
	/** Where a booking stands, in one word. */
	import type { Commission } from '$lib/api';
	import { Badge } from '$lib/components/ui';
	import type { Tone } from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { partlyPaid } from './logic';
	import { t } from './messages';

	let { commission: c, size = 'sm' }: { commission: Commission; size?: 'sm' | 'md' } = $props();

	const TONES: Record<Commission['state'], Tone> = {
		planned: 'neutral',
		requested: 'info',
		quoted: 'accent',
		commissioned: 'success',
		done: 'warning',
		rejected: 'neutral'
	};
</script>

{#if c.state === 'done'}
	<Badge {size} tone={c.paid ? 'neutral' : 'warning'}>
		{c.paid ? t('stage.done') : partlyPaid(c) ? t('partlyPaid') : t('unpaid')}
	</Badge>
{:else}
	<Badge {size} tone={TONES[c.state]}>{core(`commissionState.${c.state}`)}</Badge>
{/if}
