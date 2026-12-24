<script lang="ts">
	import { t } from '$lib/i18n/index.svelte';

	interface Props {
		/** Pixels. */
		size?: number;
		/** Read to screen readers; pass `null` when a label is next to it. */
		label?: string | null;
		class?: string;
	}
	let { size = 16, label = t('common.loading'), class: className = '' }: Props = $props();
</script>

<svg
	class="animate-spin {className}"
	width={size}
	height={size}
	viewBox="0 0 24 24"
	fill="none"
	role={label ? 'status' : undefined}
	aria-label={label ?? undefined}
	aria-hidden={label ? undefined : 'true'}
>
	<circle cx="12" cy="12" r="9" stroke="currentColor" stroke-width="3" opacity="0.22" />
	<path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" stroke-width="3" stroke-linecap="round" />
</svg>
