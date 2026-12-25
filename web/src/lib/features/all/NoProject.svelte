<script lang="ts">
	/** Every project is switched off. */
	import { Button, EmptyState } from '$lib/components/ui';
	import { projectFilter } from './filter.svelte';
	import { t } from './messages';
</script>

<EmptyState size="sm" title={t('none.title')} description={t('none.body')}>
	<Button onclick={projectFilter.showAll}>{t('filter.all')}</Button>
</EmptyState>
