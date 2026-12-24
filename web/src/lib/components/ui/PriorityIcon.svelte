<script lang="ts">
	/**
	 * A task's priority as rising bars: low one, medium two, high three, urgent a filled
	 * warning mark. Shape and colour both carry the meaning.
	 */
	import type { Priority } from '$lib/api';
	import { t } from '$lib/i18n/index.svelte';

	interface Props {
		priority: Priority;
		/** Pixels. */
		size?: number;
		/** Show the name next to the icon. */
		label?: boolean;
		class?: string;
	}
	let { priority, size = 16, label = false, class: className = '' }: Props = $props();

	const level = $derived({ low: 1, medium: 2, high: 3, urgent: 4 }[priority]);
	const color = $derived(`var(--prio-${priority})`);
	const name = $derived(t(`priority.${priority}`));
</script>

<span
	class="inline-flex shrink-0 items-center gap-1.5 {className}"
	role={label ? undefined : 'img'}
	aria-label={label ? undefined : `${t('priority.label')}: ${name}`}
>
	<svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
		{#if priority === 'urgent'}
			<rect x="1.5" y="1.5" width="13" height="13" rx="4" fill={color} />
			<path d="M8 4.6v4.2" stroke="white" stroke-width="1.9" stroke-linecap="round" />
			<circle cx="8" cy="11.3" r="1.05" fill="white" />
		{:else}
			<rect x="2" y="9.5" width="3" height="4.5" rx="1" fill={color} />
			<rect
				x="6.5"
				y="6"
				width="3"
				height="8"
				rx="1"
				fill={level >= 2 ? color : 'var(--line-strong)'}
			/>
			<rect
				x="11"
				y="2.5"
				width="3"
				height="11.5"
				rx="1"
				fill={level >= 3 ? color : 'var(--line-strong)'}
			/>
		{/if}
	</svg>
	{#if label}<span class="text-sm">{name}</span>{/if}
</span>
