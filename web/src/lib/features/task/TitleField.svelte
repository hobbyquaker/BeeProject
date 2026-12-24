<script lang="ts">
	/**
	 * The title, edited in place. Enter or leaving the field saves, Escape takes it back. While
	 * someone types, a change from elsewhere does not touch the field.
	 */
	import { onDestroy } from 'svelte';
	import type { Task, TaskSummary } from '$lib/api';
	import { t } from './messages';
	import { usePanel } from './panel.svelte';
	import TaskTitle from './TaskTitle.svelte';
	import { fullTitle } from './title';

	/** `parent`: the task this one is a subtask of. It stands before the field as a link. */
	let { task, parent = null }: { task: Task; parent?: TaskSummary | null } = $props();
	const panel = usePanel();

	let el = $state<HTMLTextAreaElement | null>(null);
	/** The text being typed; `null` while nobody types. */
	let draft = $state<string | null>(null);
	const value = $derived(draft ?? task.title);
	const done = $derived(task.status_category === 'done');

	$effect(() => {
		void value;
		if (!el) return;
		const field = el;
		const fit = () => {
			field.style.height = 'auto';
			field.style.height = `${field.scrollHeight}px`;
		};
		fit();
		if (typeof ResizeObserver === 'undefined') return;
		const observer = new ResizeObserver(fit);
		observer.observe(field.parentElement!);
		return () => observer.disconnect();
	});

	function save() {
		const text = draft?.replace(/\s+/g, ' ').trim();
		draft = null;
		if (text && text !== task.title) void panel.detail.update({ title: text }, { title: text });
	}
	function onkeydown(e: KeyboardEvent) {
		if (e.isComposing) return;
		if (e.key === 'Enter') {
			e.preventDefault();
			el?.blur();
		} else if (e.key === 'Escape') {
			e.preventDefault();
			e.stopPropagation();
			draft = null;
			el?.blur();
		}
	}
	// Going back in the browser removes the field without a blur.
	onDestroy(save);
</script>

{#if panel.canEdit}
	<!-- "Parent: [field]": the field holds only the subtask's own title. It takes the rest of
	     the line and moves below the parent part when that leaves too little room. -->
	<div class="flex min-w-0 flex-1 flex-wrap items-start gap-x-1.5">
		<h2 class="sr-only">{fullTitle(task, parent)}</h2>
		{#if parent}
			<a
				href={panel.href(parent.ref)}
				class="-mx-1 max-w-full min-w-0 rounded-md px-1 text-xl leading-7 font-semibold tracking-tight break-words text-muted transition-colors hover:bg-hover hover:text-fg"
				aria-label={t('panel.parent', { title: parent.title })}
			>
				{parent.title}:
			</a>
		{/if}
		<div class="min-w-[min(100%,12rem)] flex-1">
			<textarea
				bind:this={el}
				rows="1"
				maxlength="500"
				aria-label={t('title.label')}
				{value}
				oninput={(e) => (draft = e.currentTarget.value)}
				onblur={save}
				{onkeydown}
				class="-mx-2 -my-1 block w-[calc(100%+1rem)] resize-none overflow-hidden rounded-md bg-transparent px-2 py-1 text-xl leading-7 font-semibold tracking-tight transition-colors outline-none hover:bg-hover focus:bg-sunken focus:shadow-[inset_0_0_0_2px_var(--ring)] focus:outline-none {done
					? 'text-muted'
					: 'text-fg'}"></textarea>
		</div>
	</div>
{:else}
	<h2
		class="min-w-0 flex-1 text-xl leading-7 font-semibold tracking-tight break-words {done
			? 'text-muted'
			: 'text-fg'}"
	>
		<TaskTitle {task} {parent} wrap link={panel.href} parentClass="text-muted font-semibold" />
	</h2>
{/if}
