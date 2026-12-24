<script lang="ts">
	/** What happened that concerns me: the list of the bell (task 15) as a page. */
	import { CheckCheck } from '@lucide/svelte';
	import { onMount } from 'svelte';
	import { Button, EmptyState, ErrorState, Skeleton } from '$lib/components/ui';
	import { t as notes } from '$lib/features/notifications/messages';
	import NotificationRow from '$lib/features/notifications/NotificationRow.svelte';
	import { notifications } from '$lib/features/notifications/notifications.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { frame } from './phone.svelte';

	$effect(() => frame.onRefresh(() => notifications.load()));
	// Looking at the list: no toasts for what appears in it.
	onMount(() => {
		notifications.listOpen = true;
		return () => (notifications.listOpen = false);
	});
</script>

<svelte:head><title>{core('topbar.notifications')} · BeeProject</title></svelte:head>

<div class="flex flex-col gap-3 px-3 pt-3 pb-8">
	<div class="flex min-h-11 items-center justify-between gap-3 px-2">
		<h1 class="text-lg font-semibold tracking-tight">{core('topbar.notifications')}</h1>
		{#if notifications.unread > 0}
			<Button
				variant="ghost"
				size="sm"
				icon={CheckCheck}
				onclick={() => void notifications.markAllRead()}
			>
				{notes('readAll')}
			</Button>
		{/if}
	</div>
	{#if notifications.items.length > 0}
		{#each notifications.days as day (day.rows[0].n.id)}
			<section aria-label={day.label}>
				<h2 class="px-2 pb-1.5 text-[0.8125rem] font-semibold text-muted">{day.label}</h2>
				<ul
					class="divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface px-1"
				>
					{#each day.rows as row (row.n.id)}<NotificationRow {row} />{/each}
				</ul>
			</section>
		{/each}
	{:else if notifications.loaded}
		<EmptyState
			title={core('topbar.noNotifications')}
			description={core('topbar.noNotificationsHint')}
		/>
	{:else if notifications.error}
		<ErrorState error={notifications.error} onretry={() => void notifications.load()} />
	{:else}
		<div class="flex flex-col gap-2" aria-busy="true">
			{#each [1, 2, 3, 4] as n (n)}<Skeleton class="h-18 w-full rounded-2xl" />{/each}
		</div>
	{/if}
</div>
