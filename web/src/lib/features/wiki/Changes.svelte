<script lang="ts">
	/** What happened in the wiki, newest first. With `limit` a short list for the overview. */
	import { ArrowUpRight, RotateCcw } from '@lucide/svelte';
	import { api, type WikiRecentChange } from '$lib/api';
	import { Avatar, Button, Skeleton, toast } from '$lib/components/ui';
	import {
		formatDateTime,
		formatDay,
		formatRelative,
		formatTime,
		t as core
	} from '$lib/i18n/index.svelte';
	import { onLive, onLiveReconnect } from '$lib/stores/live.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { undelete } from './actions';
	import { t } from './messages';
	import { authorName, pageHref } from './text';
	import { wiki } from './wiki.svelte';

	let { limit }: { limit?: number } = $props();

	const SIZE = $derived(limit ?? 50);
	let list = $state.raw<WikiRecentChange[] | null>(null);
	let error = $state.raw<unknown>(null);
	let more = $state(false);
	let loadingMore = $state(false);

	async function load() {
		try {
			const got = await api.wiki.recent({ limit: SIZE });
			// Older ones that were asked for stay.
			const rest = list
				? list.slice(
						list.findIndex((x) => x.revision.revision === got.at(-1)?.revision.revision) + 1
					)
				: [];
			const joined = list && list.length > SIZE && rest.length < list.length;
			list = joined ? [...got, ...rest] : got;
			if (!joined) more = got.length === SIZE;
			error = null;
		} catch (e) {
			if (!list) error = e;
		}
	}
	$effect(() => void load());
	let soon: ReturnType<typeof setTimeout> | undefined;
	const refresh = () => {
		clearTimeout(soon);
		soon = setTimeout(load, 200);
	};
	$effect(() => () => clearTimeout(soon));
	onLive('wiki.updated', refresh);
	onLiveReconnect(refresh);

	async function loadMore() {
		if (!list?.length) return;
		loadingMore = true;
		try {
			const next = await api.wiki.recent({ limit: SIZE, before: list.at(-1)!.revision.revision });
			list = [...list, ...next];
			more = next.length === SIZE;
		} catch (e) {
			toast.error(e);
		} finally {
			loadingMore = false;
		}
	}

	const shown = $derived((list ?? []).filter((c) => c.pages.length));
	const days = $derived.by(() => {
		if (limit) return [{ day: '', list: shown }];
		const out: { day: string; list: WikiRecentChange[] }[] = [];
		for (const c of shown) {
			const day = formatDay(c.revision.created_at);
			if (out.at(-1)?.day === day) out.at(-1)!.list.push(c);
			else out.push({ day, list: [c] });
		}
		return out;
	});
</script>

{#if error}
	<p class="text-sm text-danger-text">{errorMessage(error)}</p>
	<Button size="sm" class="mt-2" onclick={load}>{core('common.retry')}</Button>
{:else if !list}
	<div class="flex flex-col gap-3" aria-busy="true">
		{#each [0, 1, 2] as i (i)}<Skeleton class="h-9 w-full rounded-lg" />{/each}
	</div>
{:else if !shown.length}
	<p class="text-sm text-muted">{t('recent.none')}</p>
{:else}
	{#each days as { day, list: entries } (day)}
		{#if day}
			<h2
				class="px-3 pt-5 pb-1 text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase first:pt-0"
			>
				{day}
			</h2>
		{/if}
		<ul class="flex flex-col">
			{#each entries as change (change.revision.revision)}
				{const r = $derived(change.revision)}
				<li class="flex gap-3 rounded-lg px-3 py-2.5 hover:bg-hover">
					<Avatar
						user={r.author ?? { id: 0, name: r.author_name, avatar_url: null }}
						class="mt-0.5"
					/>
					<div class="min-w-0 flex-1 text-sm">
						{#each change.pages as p (p.path)}
							{const there = $derived(p.change !== 'deleted' && wiki.index.has(p.path))}
							<p class="[overflow-wrap:anywhere] text-muted">
								{#if p.change !== 'deleted'}
									<a href={pageHref(p.path)} class="font-medium text-fg hover:underline">
										{p.title}
									</a>
								{:else}
									<span class="font-medium text-fg line-through decoration-subtle">{p.title}</span>
								{/if}
								{t(`recent.${p.change}`)}
								{#if there && p.change === 'changed'}
									<a
										href={pageHref(p.path, `history&rev=${r.revision}`)}
										class="ml-0.5 inline-flex items-center rounded-sm text-subtle hover:text-fg"
										aria-label={t('edit.showChange')}
										title={t('edit.showChange')}
									>
										<ArrowUpRight size={14} aria-hidden="true" />
									</a>
								{/if}
							</p>
						{/each}
						<p class="text-[0.8125rem] [overflow-wrap:anywhere] text-subtle">
							{authorName(r)}{#if !r.automatic}&nbsp;· „{r.message}“{/if}
						</p>
					</div>
					{#if change.pages.length === 1 && change.pages[0].change === 'deleted' && !wiki.index.has(change.pages[0].path) && !limit}
						<Button
							size="sm"
							icon={RotateCcw}
							onclick={() => undelete(change.pages[0].path, true, r.revision)}
						>
							{t('page.restore')}
						</Button>
					{/if}
					<time
						datetime={r.created_at}
						title={formatDateTime(r.created_at)}
						class="shrink-0 pt-0.5 text-xs text-subtle tabular"
					>
						{limit ? formatRelative(r.created_at) : formatTime(r.created_at)}
					</time>
				</li>
			{/each}
		</ul>
	{/each}
	{#if more && !limit}
		<Button variant="ghost" class="mt-3" loading={loadingMore} onclick={loadMore}>
			{t('recent.more')}
		</Button>
	{/if}
{/if}
