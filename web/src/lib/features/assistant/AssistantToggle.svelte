<script lang="ts">
	/** Opens and closes the assistant from the top bar; nothing until it is set up. */
	import { Sparkles } from '@lucide/svelte';
	import { buttonClass } from '$lib/components/ui';
	import { assistant } from './assistant.svelte';
	import { t } from './messages';
</script>

{#if assistant.ready}
	<button
		type="button"
		aria-pressed={assistant.open}
		aria-label={t('title')}
		title={t(assistant.open ? 'panel.close' : 'panel.open')}
		class="{buttonClass('ghost', 'md')} !px-2.5 aria-pressed:bg-accent-soft aria-pressed:text-fg"
		onclick={() => assistant.toggle()}
	>
		<Sparkles size={17} strokeWidth={1.9} aria-hidden="true" />
		<span class="hidden @3xl/top:inline">{t('title')}</span>
	</button>
{/if}
