<script lang="ts">
	/** The versions of a page: what each changed, how it read, and going back to one. */
	import { ArrowLeft, ChevronLeft, RotateCcw } from '@lucide/svelte';
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page as route } from '$app/state';
	import { api, type WikiDiff, type WikiPage, type WikiPageRevision } from '$lib/api';
	import {
		Avatar,
		Badge,
		Button,
		confirm,
		ErrorState,
		SegmentedControl,
		Skeleton,
		toast
	} from '$lib/components/ui';
	import { formatDateTime, formatDay, formatTime } from '$lib/i18n/index.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import DiffView from './DiffView.svelte';
	import { t } from './messages';
	import Prose from './Prose.svelte';
	import { authorName, changeText, pageHref } from './text';

	interface Props {
		path: string;
		title: string;
		/** The page as it is; null when it is deleted. */
		current: WikiPage | null;
		onrestored: (page: WikiPage) => void;
	}
	let { path, title, current, onrestored }: Props = $props();

	const SIZE = 50;
	let revisions = $state.raw<WikiPageRevision[] | null>(null);
	let error = $state.raw<unknown>(null);
	let more = $state(false);
	let loadingMore = $state(false);

	const wanted = $derived(route.url.searchParams.get('rev'));
	const chosen = $derived(revisions?.find((r) => r.revision === wanted) ?? revisions?.[0] ?? null);
	const newest = $derived(revisions?.[0]?.revision);
	const now = $derived(current?.revision);

	$effect(() => {
		void now;
		const p = path;
		const ctl = new AbortController();
		untrack(() => void load(p, ctl.signal));
		return () => ctl.abort();
	});
	async function load(p: string, signal?: AbortSignal) {
		try {
			let list = await api.wiki.history(p, { limit: SIZE, signal });
			let full = list.length === SIZE;
			// A link to a version that is further down.
			while (full && wanted && !list.some((r) => r.revision === wanted)) {
				const before = list.at(-1)!.revision;
				const next = await api.wiki.history(p, { limit: SIZE, before, signal });
				list = [...list, ...next];
				full = next.length === SIZE;
			}
			revisions = list;
			more = full;
			error = null;
		} catch (e) {
			if (!signal?.aborted) error = e;
		}
	}
	async function loadMore() {
		if (!revisions) return;
		loadingMore = true;
		try {
			const before = revisions.at(-1)!.revision;
			const next = await api.wiki.history(path, { limit: SIZE, before });
			revisions = [...revisions, ...next];
			more = next.length === SIZE;
		} catch (e) {
			toast.error(e);
		} finally {
			loadingMore = false;
		}
	}

	const days = $derived.by(() => {
		const out: { day: string; list: WikiPageRevision[] }[] = [];
		for (const r of revisions ?? []) {
			const day = formatDay(r.created_at);
			if (out.at(-1)?.day === day) out.at(-1)!.list.push(r);
			else out.push({ day, list: [r] });
		}
		return out;
	});

	// ---- The chosen version --------------------------------------------------------------------

	type Mode = 'changes' | 'compare' | 'read';
	let picked = $state<Mode>('changes');
	let shown = $state.raw<{
		revision: string;
		mode: Mode;
		diff?: WikiDiff;
		page?: WikiPage;
	} | null>(null);
	let failed = $state.raw<unknown>(null);

	const isDeleted = $derived(chosen?.change === 'deleted');
	const modes = $derived([
		{ value: 'changes' as const, label: t('history.changes') },
		...(chosen && chosen.revision !== newest && !isDeleted && current
			? [{ value: 'compare' as const, label: t('history.compare') }]
			: []),
		...(isDeleted ? [] : [{ value: 'read' as const, label: t('history.read') }])
	]);
	const mode = $derived(modes.some((m) => m.value === picked) ? picked : 'changes');
	const revision = $derived(chosen?.revision);

	$effect(() => {
		if (!revision) return;
		const ctl = new AbortController();
		void show(revision, mode, ctl.signal);
		return () => ctl.abort();
	});
	async function show(revision: string, mode: Mode, signal: AbortSignal) {
		try {
			const next =
				mode === 'read'
					? { page: await api.wiki.page(path, { revision, signal }) }
					: {
							diff: await api.wiki.diff(path, {
								...(mode === 'compare' ? { from: revision } : { to: revision }),
								signal
							})
						};
			failed = null;
			shown = { revision, mode, ...next };
		} catch (e) {
			if (!signal.aborted) failed = e;
		}
	}

	/** On a phone the list and the version take turns. */
	const detail = $derived(!!wanted);
	const revHref = (r: WikiPageRevision) => pageHref(path, `history&rev=${r.revision}`);

	async function restore(r: WikiPageRevision) {
		const when = formatDateTime(r.created_at);
		const ok =
			!current ||
			(await confirm({
				title: t('history.restoreTitle'),
				body: t('history.restoreBody', { when }),
				confirmLabel: t('history.restoreNow')
			}));
		if (!ok) return;
		try {
			const page = await api.wiki.restore(path, r.revision);
			onrestored(page);
			await goto(pageHref(page.path));
			toast.success(
				current ? t('history.restored', { when }) : t('delete.restored', { title: page.title })
			);
		} catch (e) {
			toast.error(e);
		}
	}
</script>

<div class="mx-auto flex w-full max-w-[78rem] flex-col px-4 pt-5 pb-16 sm:px-8">
	<div class={detail ? '@max-[56rem]:hidden' : ''}>
		{#if current}
			<Button variant="ghost" size="sm" icon={ArrowLeft} href={pageHref(path)} class="-ml-2.5">
				{t('history.back')}
			</Button>
		{/if}
		<h1 class="mt-2 mb-5 text-xl font-semibold tracking-tight [overflow-wrap:anywhere] text-fg">
			{t('history.title', { title })}
		</h1>
	</div>

	{#if error && !revisions}
		<ErrorState {error} onretry={() => load(path)} />
	{:else if !revisions}
		<div class="flex flex-col gap-2" aria-busy="true">
			{#each [0, 1, 2, 3] as i (i)}<Skeleton class="h-12 w-72 rounded-lg" />{/each}
		</div>
	{:else}
		<div class="flex items-start gap-8">
			<nav
				aria-label={t('history.choose')}
				class="w-full @min-[56rem]:sticky @min-[56rem]:top-5 @min-[56rem]:max-h-[calc(100dvh-6rem)] @min-[56rem]:w-72 @min-[56rem]:shrink-0 @min-[56rem]:overflow-y-auto {detail
					? '@max-[56rem]:hidden'
					: ''}"
			>
				{#each days as { day, list } (day)}
					<h2
						class="px-2.5 pt-3 pb-1 text-[0.6875rem] font-semibold tracking-wider text-subtle uppercase first:pt-0"
					>
						{day}
					</h2>
					<ul class="flex flex-col gap-0.5">
						{#each list as r (r.revision)}
							{const active = $derived(r === chosen)}
							<li>
								<a
									href={revHref(r)}
									aria-current={active ? 'true' : undefined}
									class="flex gap-2.5 rounded-lg px-2.5 py-2 transition-colors {active
										? '@min-[56rem]:bg-accent-soft'
										: 'hover:bg-hover'}"
								>
									<Avatar
										user={r.author ?? { id: 0, name: r.author_name, avatar_url: null }}
										class="mt-0.5"
									/>
									<span class="min-w-0 flex-1">
										<span class="flex items-baseline gap-2">
											<span class="truncate text-sm font-medium text-fg">{authorName(r)}</span>
											<span class="ml-auto shrink-0 text-xs text-subtle tabular">
												{formatTime(r.created_at)}
											</span>
										</span>
										<span
											class="line-clamp-2 text-[0.8125rem] leading-snug [overflow-wrap:anywhere] {r.automatic
												? 'text-subtle'
												: 'text-muted'}"
										>
											{changeText(r, r.change)}
										</span>
									</span>
								</a>
							</li>
						{/each}
					</ul>
				{/each}
				{#if more}
					<Button variant="ghost" size="sm" class="mt-2" loading={loadingMore} onclick={loadMore}>
						{t('history.more')}
					</Button>
				{/if}
			</nav>

			{#if chosen}
				<section
					class="min-w-0 flex-1 {detail ? '' : '@max-[56rem]:hidden'}"
					aria-label={formatDateTime(chosen.created_at)}
				>
					<Button
						variant="ghost"
						size="sm"
						icon={ChevronLeft}
						href={pageHref(path, 'history')}
						class="mb-2 -ml-2.5 @min-[56rem]:hidden"
					>
						{t('history.choose')}
					</Button>
					<div class="flex flex-wrap items-start justify-between gap-3">
						<div class="min-w-0">
							<h2 class="flex items-center gap-2 text-base font-semibold text-fg">
								{formatDateTime(chosen.created_at)}
								{#if chosen.revision === newest && current}
									<Badge tone="accent">{t('history.now')}</Badge>
								{/if}
							</h2>
							<p class="text-[0.8125rem] [overflow-wrap:anywhere] text-muted">
								{authorName(chosen)} · {changeText(chosen, chosen.change)}
							</p>
						</div>
						{#if chosen.revision !== newest || !current}
							<Button icon={RotateCcw} onclick={() => restore(chosen)}>
								{t(current ? 'history.restore' : 'page.restore')}
							</Button>
						{/if}
					</div>
					{#if modes.length > 1}
						<div class="mt-4 max-w-full overflow-x-auto">
							<SegmentedControl
								value={mode}
								onchange={(v) => (picked = v)}
								options={modes}
								label={t('action.history')}
								size="sm"
							/>
						</div>
					{/if}

					<div
						class="mt-4 overflow-hidden rounded-xl border border-line bg-surface shadow-xs transition-opacity {shown &&
						(shown.revision !== chosen.revision || shown.mode !== mode)
							? 'opacity-60'
							: ''}"
					>
						{#if failed}
							<p class="px-5 py-6 text-sm text-danger-text">{errorMessage(failed)}</p>
						{:else if shown?.page}
							<div class="px-5 py-6 sm:px-8">
								<h3 class="mb-5 text-2xl font-bold tracking-tight text-fg">{shown.page.title}</h3>
								<Prose source={shown.page.body} prefix="alt-" />
							</div>
						{:else if shown?.diff}
							{const d = $derived(shown.diff)}
							<div class="py-4">
								{#if d.from && d.old_title !== d.new_title}
									<p class="mb-3 px-4 text-sm font-medium text-fg">
										{t('history.renamed', { from: d.old_title, to: d.new_title })}
									</p>
								{/if}
								{#if !d.from}
									<p class="mb-3 px-4 text-[0.8125rem] text-muted">{t('history.first')}</p>
									<DiffView before="" after={d.new} />
								{:else if d.old === d.new}
									<p class="px-4 text-sm text-muted">
										{t(shown.mode === 'compare' ? 'history.sameNow' : 'history.same')}
									</p>
								{:else}
									<DiffView before={d.old} after={d.new} />
								{/if}
							</div>
						{:else}
							<div class="flex flex-col gap-3 p-5">
								<Skeleton class="h-4 w-2/3" /><Skeleton class="h-4 w-full" />
								<Skeleton class="h-4 w-1/2" />
							</div>
						{/if}
					</div>
				</section>
			{/if}
		</div>
	{/if}
</div>
