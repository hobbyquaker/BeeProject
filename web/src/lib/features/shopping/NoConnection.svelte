<script lang="ts">
	/**
	 * The app was started without a connection and this page needs one. The shopping lists that are on
	 * the device are one tap away.
	 */
	import { CloudOff, ShoppingCart } from '@lucide/svelte';
	import { projectHref } from '$lib/components/shell';
	import { Button, EmptyState } from '$lib/components/ui';
	import { toPhone } from '$lib/features/mobile/layout';
	import { phone } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { kept } from '$lib/stores/kept';
	import { t } from './messages';

	let { onretry }: { onretry: () => void } = $props();

	const lists = kept.lists().slice(0, 3);
	function href(key: string): string {
		const pathname = projectHref(key, 'shopping');
		return (phone.wanted && toPhone({ pathname, search: '', hash: '' })) || pathname;
	}
</script>

<EmptyState
	icon={CloudOff}
	title={t('sync.noConnection')}
	description={lists.length > 0 ? t('sync.haveLists') : t('sync.needsConnection')}
>
	<div class="flex w-full flex-col items-stretch gap-2">
		{#each lists as p (p.id)}
			<Button variant="primary" size="lg" icon={ShoppingCart} href={href(p.key)}>
				<span class="truncate">{t('sync.list', { project: p.name })}</span>
			</Button>
		{/each}
		<Button size="lg" onclick={onretry}>{core('common.retry')}</Button>
	</div>
</EmptyState>
