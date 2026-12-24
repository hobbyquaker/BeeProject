<script lang="ts">
	/** Stands in for a view until its roadmap task replaces the route. */
	import { t } from '$lib/i18n/index.svelte';
	import Badge from './Badge.svelte';
	import EmptyState from './EmptyState.svelte';
	import PageHeader from './PageHeader.svelte';
	import type { IconComponent } from './types';

	interface Props {
		title: string;
		/** The roadmap task that builds this view. */
		task: number;
		icon: IconComponent;
	}
	let { title, task, icon }: Props = $props();
</script>

<PageHeader {title}>
	{#snippet aside()}
		<Badge tone="accent">{t('placeholder.badge', { task })}</Badge>
	{/snippet}
</PageHeader>
<div class="px-4 sm:px-6 lg:px-8" data-placeholder-task={task}>
	<div class="rounded-2xl border border-dashed border-line-strong">
		<EmptyState
			{icon}
			title={t('placeholder.title')}
			description={t('placeholder.body', { task })}
		/>
	</div>
</div>
