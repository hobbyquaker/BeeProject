<script lang="ts">
	import { page } from '$app/state';
	import { Button, EmptyState } from '$lib/components/ui';
	import { t } from '$lib/i18n/index.svelte';
</script>

<div class="flex min-h-dvh items-center justify-center">
	<EmptyState
		title={page.status === 404 ? t('error.page404') : t('error.title')}
		description={page.status === 404 ? t('error.page404Hint') : page.error?.message}
	>
		<Button variant="primary" href="/">{t('error.home')}</Button>
	</EmptyState>
</div>
