<script lang="ts">
	/**
	 * Two people changed the same place of a page. Shows each such place with both versions next to
	 * each other and lets one choose; what fits together by itself is already put together.
	 */
	import { Check } from '@lucide/svelte';
	import type { WikiPage } from '$lib/api';
	import { Button } from '$lib/components/ui';
	import { errorMessage } from '$lib/utils/errors';
	import { t as core } from '$lib/i18n/index.svelte';
	import { compareThree, resolve, wordParts, type Choice } from './diff';
	import DiffLine from './DiffLine.svelte';
	import { t } from './messages';

	interface Text {
		title: string;
		body: string;
	}
	interface Props {
		base: Text;
		mine: Text;
		theirs: WikiPage;
		onsave: (result: Text) => Promise<void>;
		/** Continue in the editor with this text. */
		onedit: (text: Text) => void;
		oncancel: () => void;
	}
	let { base, mine, theirs, onsave, onedit, oncancel }: Props = $props();

	const name = $derived(theirs.updated_by?.name ?? '?');
	const segments = $derived(compareThree(base.body, mine.body, theirs.body));
	const titleClash = $derived(
		mine.title !== theirs.title && mine.title !== base.title && theirs.title !== base.title
	);
	const count = $derived(
		segments.filter((s) => s.kind === 'conflict').length + (titleClash ? 1 : 0)
	);
	let choices = $state<(Choice | undefined)[]>([]);
	let titleChoice = $state<'mine' | 'theirs' | undefined>();
	const left = $derived(
		count -
			segments
				.filter((s) => s.kind === 'conflict')
				.reduce((n, _, i) => n + (choices[i] ? 1 : 0), 0) -
			(titleClash && titleChoice ? 1 : 0)
	);
	const result = $derived<Text>({
		title: titleClash
			? titleChoice === 'theirs'
				? theirs.title
				: mine.title
			: mine.title === base.title
				? theirs.title
				: mine.title,
		body: resolve(segments, choices)
	});

	let saving = $state(false);
	let error = $state<string | null>(null);
	/** Conflicts are numbered in the order of the text. */
	const numbered = $derived.by(() => {
		let n = 0;
		return segments.map((s) => ({ s, n: s.kind === 'conflict' ? n++ : -1 }));
	});

	function all(choice: 'mine' | 'theirs') {
		choices = segments.filter((s) => s.kind === 'conflict').map(() => choice);
		titleChoice = choice;
	}
	async function save() {
		saving = true;
		error = null;
		try {
			await onsave(result);
		} catch (e) {
			error = errorMessage(e);
		} finally {
			saving = false;
		}
	}
	/** Only the lines next to a conflict: enough to see where it is. */
	function around(lines: string[], first: boolean, last: boolean) {
		const text = lines.filter((l) => l.trim());
		const from = first ? [] : text.slice(0, 1);
		const to = last ? [] : text.slice(from.length).slice(-2);
		return { from, to, hidden: text.length - from.length - to.length };
	}
</script>

{#snippet side(
	which: 'mine' | 'theirs',
	text: string[],
	other: string[],
	chosen: boolean,
	pick: () => void
)}
	{const parts = $derived(
		wordParts(other.join('\n'), text.join('\n')).filter((p) => p.kind !== 'del')
	)}
	<div
		class="flex min-w-0 flex-1 flex-col rounded-lg border bg-surface transition-[border-color,box-shadow,opacity] {chosen
			? 'border-accent ring-1 ring-accent'
			: 'border-line'}"
	>
		<p class="px-3.5 pt-2.5 text-xs font-semibold text-muted">
			{which === 'mine' ? t('conflict.mine') : t('conflict.theirs', { name })}
		</p>
		<div class="flex-1 px-3.5 py-2">
			{#if text.join('').trim()}
				<DiffLine {parts} />
			{:else}
				<p class="text-sm text-subtle italic">{t('conflict.nothing')}</p>
			{/if}
		</div>
		<div class="px-2.5 pb-2.5">
			<Button
				size="sm"
				variant={chosen ? 'primary' : 'secondary'}
				icon={chosen ? Check : undefined}
				aria-pressed={chosen}
				onclick={pick}
			>
				{t(which === 'mine' ? 'conflict.useMine' : 'conflict.useTheirs')}
			</Button>
		</div>
	</div>
{/snippet}

<div class="mx-auto flex w-full max-w-[60rem] flex-col px-4 pb-10 sm:px-8">
	<div
		class="sticky top-0 z-20 -mx-4 flex flex-wrap items-center gap-2 bg-canvas/90 px-4 py-3 backdrop-blur-md sm:-mx-8 sm:px-8"
	>
		<p class="min-w-0 flex-1 text-[0.8125rem] text-muted" role="status">
			{t('conflict.left', { count: left })}
		</p>
		<Button variant="ghost" onclick={oncancel} disabled={saving}>{core('common.cancel')}</Button>
		<Button onclick={() => onedit(result)} disabled={saving}>{t('conflict.byHand')}</Button>
		<Button variant="primary" disabled={left > 0} loading={saving} onclick={save}>
			{t('edit.save')}
		</Button>
	</div>

	<h1 class="mt-3 text-xl font-semibold tracking-tight text-fg">{t('conflict.title')}</h1>
	<p class="mt-1.5 max-w-[42rem] text-sm text-pretty text-muted">
		{count ? t('conflict.intro', { name, count }) : t('conflict.introNone', { name })}
	</p>
	{#if count > 1}
		<div class="mt-3 flex flex-wrap gap-2">
			<Button size="sm" onclick={() => all('mine')}>{t('conflict.allMine')}</Button>
			<Button size="sm" onclick={() => all('theirs')}>{t('conflict.allTheirs')}</Button>
		</div>
	{/if}
	{#if error}
		<p class="mt-4 rounded-lg bg-danger-soft px-3.5 py-2.5 text-sm text-danger-text" role="alert">
			{error}
		</p>
	{/if}

	<div class="mt-6 flex flex-col gap-3">
		{#if titleClash}
			<section class="rounded-xl bg-sunken p-3">
				<h2 class="px-1 pb-2 text-xs font-semibold text-muted">{t('conflict.pageTitle')}</h2>
				<div class="flex gap-3 max-sm:flex-col">
					{@render side(
						'mine',
						[mine.title],
						[theirs.title],
						titleChoice === 'mine',
						() => (titleChoice = 'mine')
					)}
					{@render side(
						'theirs',
						[theirs.title],
						[mine.title],
						titleChoice === 'theirs',
						() => (titleChoice = 'theirs')
					)}
				</div>
			</section>
		{/if}
		{#each numbered as { s, n }, i (i)}
			{#if s.kind === 'agreed'}
				{const near = $derived(around(s.lines, i === 0, i === numbered.length - 1))}
				<div class="px-4 text-muted">
					{#each near.from as line, j (j)}<DiffLine parts={[{ kind: 'same', text: line }]} />{/each}
					{#if near.hidden > 0}
						<p class="py-1 text-xs text-subtle">⋯ {t('history.gap', { count: near.hidden })}</p>
					{/if}
					{#each near.to as line, j (j)}<DiffLine parts={[{ kind: 'same', text: line }]} />{/each}
				</div>
			{:else}
				<section class="rounded-xl bg-sunken p-3">
					<div class="flex gap-3 max-sm:flex-col">
						{@render side(
							'mine',
							s.mine,
							s.theirs,
							choices[n] === 'mine',
							() => (choices[n] = 'mine')
						)}
						{@render side(
							'theirs',
							s.theirs,
							s.mine,
							choices[n] === 'theirs',
							() => (choices[n] = 'theirs')
						)}
					</div>
					{#if s.mine.join('').trim() && s.theirs.join('').trim()}
						<div class="mt-2.5 flex justify-center">
							<Button
								size="sm"
								variant={choices[n] === 'both' ? 'primary' : 'ghost'}
								icon={choices[n] === 'both' ? Check : undefined}
								aria-pressed={choices[n] === 'both'}
								onclick={() => (choices[n] = 'both')}
							>
								{t('conflict.useBoth')}
							</Button>
						</div>
					{/if}
				</section>
			{/if}
		{/each}
	</div>
</div>
