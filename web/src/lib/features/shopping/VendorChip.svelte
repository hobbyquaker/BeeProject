<script lang="ts">
	/** Where to buy it: a link to the article (new tab) when there is one, else just the shop. */
	import { ExternalLink, Store } from '@lucide/svelte';
	import { webUrl } from './logic';
	import { t } from './messages';

	let { vendor, url }: { vendor: string | null; url: string | null } = $props();
	const href = $derived(webUrl(url));
	const cls =
		'relative inline-flex h-5 max-w-48 min-w-0 items-center gap-1 rounded-full border px-2 text-xs font-medium';
</script>

{#if href}
	<a
		{href}
		target="_blank"
		rel="noopener noreferrer"
		aria-label={t('item.open', { vendor: vendor ?? t('item.link') })}
		class="{cls} border-line bg-sunken text-muted transition-colors before:absolute before:-inset-x-1 before:-inset-y-1.5 hover:border-line-strong hover:text-accent-text touch:h-7 touch:px-2.5"
	>
		<span class="truncate">{vendor ?? t('item.link')}</span>
		<ExternalLink size={11} strokeWidth={2.2} class="shrink-0" aria-hidden="true" />
	</a>
{:else if vendor}
	<span class="{cls} border-transparent bg-sunken text-muted">
		<Store size={11} strokeWidth={2.2} class="shrink-0" aria-hidden="true" />
		<span class="truncate">{vendor}</span>
	</span>
{/if}
