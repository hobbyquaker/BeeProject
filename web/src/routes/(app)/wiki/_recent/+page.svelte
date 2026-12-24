<script lang="ts">
	import Changes from '$lib/features/wiki/Changes.svelte';
	import { t } from '$lib/features/wiki/messages';
</script>

<svelte:head><title>{t('recent.title')} · Wiki · BeeProject</title></svelte:head>

<div class="mx-auto w-full max-w-[46rem] px-4 pt-6 pb-16 sm:px-8">
	<h1 class="px-3 text-xl font-semibold tracking-tight text-fg">{t('recent.title')}</h1>
	<p class="mb-5 px-3 text-sm text-muted">{t('recent.intro')}</p>
	<Changes />
</div>
