<script lang="ts">
	/**
	 * The bell in the top bar: how many are unread, and the list by day. It also keeps the
	 * notifications live (toasts for new ones) for as long as it is mounted.
	 */
	import { Bell, CheckCheck } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import {
		Button,
		CountBadge,
		EmptyState,
		ErrorState,
		IconButton,
		Popover,
		Skeleton
	} from '$lib/components/ui';
	import { t as core } from '$lib/i18n/index.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { t } from './messages';
	import NotificationRow from './NotificationRow.svelte';
	import { LIMIT, notifications } from './notifications.svelte';

	$effect(() => notifications.connect());

	$effect(() => {
		const ref = taskPanel.ref;
		if (ref && notifications.loaded) untrack(() => void notifications.markTaskRead(ref));
	});

	const unread = $derived(notifications.unread);
</script>

<Popover
	bind:open={notifications.listOpen}
	align="end"
	label={core('topbar.notifications')}
	class="!flex max-h-[min(36rem,var(--bits-popover-content-available-height))] w-[calc(100vw-1rem)] flex-col !overflow-hidden sm:w-[25rem]"
>
	{#snippet trigger(props)}
		<span class="relative inline-flex">
			<IconButton {...props} icon={Bell} label={t('bell', { count: unread })} />
			<span
				class="pointer-events-none absolute top-0.5 right-0.5 rounded-full {unread > 0
					? 'animate-pop-in ring-2 ring-canvas'
					: ''}"
				aria-hidden="true"
			>
				<CountBadge count={unread} />
			</span>
		</span>
	{/snippet}

	{#if notifications.items.length > 0}
		<header class="flex h-12 shrink-0 items-center justify-between border-b border-line pr-2 pl-4">
			<h2 class="text-sm font-semibold text-fg">{core('topbar.notifications')}</h2>
			{#if unread > 0}
				<Button
					variant="ghost"
					size="sm"
					icon={CheckCheck}
					onclick={() => void notifications.markAllRead()}
				>
					{t('readAll')}
				</Button>
			{/if}
		</header>
		<div class="min-h-0 flex-1 overflow-y-auto overscroll-contain px-1.5 pb-1.5">
			{#each notifications.days as day (day.rows[0].n.id)}
				<section aria-label={day.label}>
					<h3 class="sticky top-0 z-10 bg-raised px-2.5 pt-3 pb-1 text-xs font-medium text-subtle">
						{day.label}
					</h3>
					<ul>
						{#each day.rows as row (row.n.id)}<NotificationRow {row} />{/each}
					</ul>
				</section>
			{/each}
			{#if notifications.items.length >= LIMIT}
				<p class="px-2.5 py-3 text-center text-xs text-subtle">{t('older')}</p>
			{/if}
		</div>
	{:else if notifications.loaded}
		<EmptyState
			size="sm"
			title={core('topbar.noNotifications')}
			description={core('topbar.noNotificationsHint')}
		/>
	{:else if notifications.error}
		<ErrorState error={notifications.error} size="sm" onretry={() => void notifications.load()} />
	{:else}
		<div class="flex flex-col gap-4 p-4" aria-busy="true">
			{#each [0, 1, 2] as i (i)}
				<div class="flex gap-3">
					<Skeleton class="size-8 rounded-full" />
					<div class="flex flex-1 flex-col gap-2">
						<Skeleton class="h-3.5 w-3/4" />
						<Skeleton class="h-3 w-1/2" />
					</div>
				</div>
			{/each}
		</div>
	{/if}
</Popover>
