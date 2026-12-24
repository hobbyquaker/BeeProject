<script lang="ts">
	/** "Als Nächstes": the ranked list of what to do next, below it what others do and what still waits. */
	import { flip } from 'svelte/animate';
	import { cubicOut } from 'svelte/easing';
	import { prefersReducedMotion } from 'svelte/motion';
	import { fade, fly } from 'svelte/transition';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Button, ErrorState, PageHeader, Skeleton } from '$lib/components/ui';
	import { AskButton, assistantMessages } from '$lib/features/assistant';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import BlockedItem from './BlockedItem.svelte';
	import { filterParam, parseFilter, type TodoFilter } from './logic';
	import { t } from './messages';
	import { TodoList } from './todo.svelte';
	import TodoEmpty from './TodoEmpty.svelte';
	import TodoFilterBar from './TodoFilterBar.svelte';
	import TodoItem from './TodoItem.svelte';
	import WaitingItem from './WaitingItem.svelte';

	const list = new TodoList();
	const projectId = $derived(currentProject.project!.id);
	// In the URL, so a reload, a link and the back button keep it.
	const filter = $derived(parseFilter(page.url.searchParams.get('who')));

	/** What waits matters less than what can be done: a long list starts folded. */
	const BLOCKED_SHOWN = 6;
	let allBlocked = $state(false);
	const shownBlocked = $derived(
		allBlocked || list.blocked.length <= BLOCKED_SHOWN + 2
			? list.blocked
			: list.blocked.slice(0, BLOCKED_SHOWN)
	);

	$effect(() => list.open(projectId, filter));
	$effect(() => list.connect());

	function setFilter(next: TodoFilter) {
		const url = new URL(page.url.href);
		const param = filterParam(next);
		if (param) url.searchParams.set('who', param);
		else url.searchParams.delete('who');
		void goto(url.pathname + url.search, { reset: false, replace: true });
	}

	const ms = (n: number) => (prefersReducedMotion.current ? 0 : n);

	/** Up and down go from task to task. */
	function onkeydown(e: KeyboardEvent) {
		if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
		if (!(e.target as Element).matches('[data-todo-link]')) return;
		const links = [
			...(e.currentTarget as Element).querySelectorAll<HTMLElement>('[data-todo-link]')
		];
		const to = links[links.indexOf(e.target as HTMLElement) + (e.key === 'ArrowDown' ? 1 : -1)];
		if (!to) return;
		e.preventDefault();
		to.focus();
	}
</script>

<div class="mx-auto w-full max-w-4xl">
	<PageHeader
		title={core('nav.todo')}
		count={list.next.length > 0 ? t('todo.count', { count: list.next.length }) : null}
	>
		{#snippet actions()}
			{#if list.next.length > 0}
				<AskButton
					size="md"
					label={assistantMessages('ask.next')}
					question={assistantMessages('ask.next')}
				/>
			{/if}
			<TodoFilterBar value={filter} onchange={setFilter} />
		{/snippet}
	</PageHeader>

	<!-- svelte-ignore a11y_no_static_element_interactions -->
	<div class="px-4 pb-16 sm:px-6 lg:px-8" aria-busy={list.loading} {onkeydown}>
		{#if list.error}
			<ErrorState error={list.error} onretry={() => list.reload()} />
		{:else if !list.loaded}
			<div class="flex flex-col gap-2">
				<Skeleton class="mb-6 h-52 w-full rounded-2xl" />
				{#each [1, 2, 3, 4] as n (n)}<Skeleton class="h-[4.75rem] w-full rounded-xl" />{/each}
			</div>
		{:else}
			{#if list.next.length === 0}
				<TodoEmpty
					{filter}
					waiting={list.blocked.length > 0}
					provider={list.waiting.length > 0}
					onshowall={() => setFilter('all')}
				/>
			{/if}
			<ol class="flex flex-col gap-2" aria-label={t('todo.listLabel')}>
				{#each list.next as entry, i (entry.task.id)}
					<li
						animate:flip={{ duration: ms(420), easing: cubicOut }}
						in:fade={{ duration: ms(240) }}
						out:fly={{ duration: ms(260), x: 36, easing: cubicOut }}
						aria-posinset={i + 1}
						aria-setsize={list.next.length}
					>
						<TodoItem {list} {entry} rank={i + 1} />
						{#if i === 0 && list.next.length > 1}
							<h2 class="mt-7 mb-1 text-sm font-semibold text-muted">{t('todo.then')}</h2>
						{/if}
					</li>
				{/each}
			</ol>

			{#if list.waiting.length > 0}
				<section class="mt-10" aria-labelledby="todo-waiting">
					<h2 id="todo-waiting" class="flex items-center gap-2 text-sm font-semibold text-muted">
						{t('waiting.title')}
						<span class="font-normal text-subtle tabular">{list.waiting.length}</span>
					</h2>
					<p class="mt-0.5 mb-3 text-[0.8125rem] text-muted">{t('waiting.hint')}</p>
					<ul class="flex flex-col gap-2">
						{#each list.waiting as entry (entry.task.id)}
							<li
								animate:flip={{ duration: ms(420), easing: cubicOut }}
								in:fade={{ duration: ms(240) }}
								out:fade={{ duration: ms(180) }}
							>
								<WaitingItem {entry} />
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			{#if list.blocked.length > 0}
				<section class="mt-10" aria-labelledby="todo-blocked">
					<h2 id="todo-blocked" class="flex items-center gap-2 text-sm font-semibold text-muted">
						{t('blocked.title')}
						<span class="font-normal text-subtle tabular">{list.blocked.length}</span>
					</h2>
					<p class="mt-0.5 mb-3 text-[0.8125rem] text-muted">{t('blocked.hint')}</p>
					<ul class="flex flex-col gap-2">
						{#each shownBlocked as entry (entry.task.id)}
							<li
								animate:flip={{ duration: ms(420), easing: cubicOut }}
								in:fade={{ duration: ms(240) }}
								out:fade={{ duration: ms(180) }}
							>
								<BlockedItem {entry} />
							</li>
						{/each}
					</ul>
					{#if shownBlocked.length < list.blocked.length}
						<Button variant="ghost" class="mt-2" onclick={() => (allBlocked = true)}>
							{t('blocked.more', { count: list.blocked.length - shownBlocked.length })}
						</Button>
					{/if}
				</section>
			{/if}
		{/if}
	</div>
</div>
