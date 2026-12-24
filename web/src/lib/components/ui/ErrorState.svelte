<script lang="ts">
	/**
	 * Something could not be loaded: the same sentence everywhere, the reason, and "try again".
	 *
	 *   {#if list.error}<ErrorState error={list.error} onretry={() => list.reload()} />{/if}
	 */
	import { CloudAlert } from '@lucide/svelte';
	import type { Snippet } from 'svelte';
	import { t } from '$lib/i18n/index.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import Button from './Button.svelte';
	import EmptyState from './EmptyState.svelte';

	interface Props {
		error: unknown;
		onretry?: () => void;
		size?: 'sm' | 'md';
		class?: string;
		/** Another way on, next to or instead of "try again". */
		children?: Snippet;
	}
	let { error, onretry, size = 'md', class: className = '', children }: Props = $props();
</script>

<div role="alert">
	<EmptyState
		icon={CloudAlert}
		title={t('error.title')}
		description={errorMessage(error)}
		{size}
		class={className}
	>
		{#if onretry}
			<Button variant="primary" size={size === 'sm' ? 'sm' : 'md'} onclick={onretry}>
				{t('common.retry')}
			</Button>
		{/if}
		{@render children?.()}
	</EmptyState>
</div>
