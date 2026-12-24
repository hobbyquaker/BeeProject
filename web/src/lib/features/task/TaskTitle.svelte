<script lang="ts">
	/**
	 * A task's name where it stands alone. A subtask shows as "Parent: Subtask" (roadmap item
	 * 47): the parent part in the same size and a calmer colour, the subtask's own title in the
	 * colour of the surrounding text. A task of its own shows just its title.
	 *
	 *   <TaskTitle {task} />                         one line; the parent part gives way first
	 *   <TaskTitle {task} wrap />                    may wrap (a heading)
	 *   <TaskTitle {task} wrap cap />                wraps inside a line-clamp: a long parent is cut
	 *   <TaskTitle {task} parent={group.parent} />   the parent as an overview sent it
	 *   <TaskTitle {task} link={panel.href} />       the parent part is a link to the parent
	 *   <TaskTitle {task} bare />                    inside the parent's own list: no prefix
	 *
	 * Without `parent` it comes from the task cache, which fetches it once when it is missing.
	 * Colour, size, weight and strike-through are the caller's: put them on the element around.
	 * For a string (tab title, toast, aria-label) use `titleOf` from `./title`.
	 */
	import type { Snippet } from 'svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import type { TaskLink, TaskSummary } from '$lib/api';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { t } from './messages';
	import { parentPart } from './title';

	interface Props {
		task: Pick<TaskSummary, 'title' | 'parent_id'>;
		/** The parent when the caller has it; `null` says there is none to show. */
		parent?: TaskLink | null;
		/** No prefix: the parent is the context already. */
		bare?: boolean;
		/** Let the name wrap instead of cutting it to one line; 'phone': only below `sm`. */
		wrap?: boolean | 'phone';
		/**
		 * While wrapping, cut a long parent part (to this many characters, 20 for `true`): for
		 * places with two lines at most, where it would push the subtask's title out.
		 */
		cap?: boolean | number;
		/** Where the parent part leads (from the parent's ref). Not inside another link. */
		link?: (ref: string) => string;
		/** Classes for the parent part instead of the calm default. */
		parentClass?: string;
		/** The subtask's own title, drawn by the caller (search hits marked). */
		children?: Snippet;
		/** The same for the parent part. */
		parentText?: Snippet<[string]>;
	}
	let {
		task,
		parent,
		bare = false,
		wrap = false,
		cap = false,
		link,
		parentClass = 'text-muted',
		children,
		parentText
	}: Props = $props();

	const above = $derived(bare ? null : parent !== undefined ? parent : tasks.parentOf(task));
	const part = $derived(parentPart(above));
	/** Written in the template it would be trimmed. */
	const space = ' ';
	const wide = new MediaQuery('width >= 40rem', true);
	const mode = $derived(
		wrap === false ? 'tt-line' : wrap === 'phone' ? 'tt-wrap tt-phone' : 'tt-wrap'
	);
	/** The parent part as it is written when `cap` shortens it. */
	const shown = $derived.by(() => {
		if (part === null || !cap || wrap === false) return part;
		// On a wide screen 'phone' is one line, which the style sheet cuts.
		if (wrap === 'phone' && wide.current) return part;
		const max = cap === true ? 20 : cap;
		return part.length > max ? part.slice(0, max - 1).trimEnd() + '…' : part;
	});
</script>

{#snippet own()}{#if children}{@render children()}{:else}{task.title}{/if}{/snippet}
{#snippet prefix(text: string)}{#if parentText}{@render parentText(
			text
		)}{:else}{text}{/if}{/snippet}
<!-- The parent part: a link where the caller says so. The colon is inside it, so the ellipsis takes its
     place where the line is too short, and a screen reader hears no gap before it. -->
{#snippet head(text: string, ref: string)}{#if link}<a
			href={link(ref)}
			class="tt-parent rounded-xs hover:underline {parentClass}"
			aria-label={t('panel.parent', { title: text })}
		>
			{@render prefix(shown ?? text)}
		</a><span class="tt-colon {parentClass}">:</span>{:else}<span
			class="tt-parent {parentClass}"
			title={shown === text ? undefined : text}
		>
			{@render prefix(shown ?? text)}:
		</span>{/if}{/snippet}

{#if part === null || !above}
	<span class={mode}><span class="tt-own">{@render own()}</span></span>
{:else}
	<!-- No white space between the parts: the text reads "Parent: Subtask". -->
	<span class={mode} style="--tt-min:{Math.min(part.length + 0.3, 5)}ch">
		<span class="tt-head">
			{@render head(part, above.ref)}<span class="tt-gap">{space}</span>
		</span><span class="tt-own">{@render own()}</span>
	</span>
{/if}

<style>
	/* One line: the parent part gives way first and keeps a few letters; the subtask's own
	   title is cut only when it does not fit beside those. The parent part and the space
	   after it (.tt-head) lie in the line itself. */
	.tt-line {
		display: flex;
		min-width: 0;
		max-width: 100%;
		align-items: baseline;
	}
	.tt-line > .tt-head {
		display: contents;
	}
	.tt-line .tt-parent,
	.tt-line > .tt-own {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.tt-line .tt-parent {
		flex: 0 1 auto;
		min-width: var(--tt-min);
	}
	.tt-line .tt-colon,
	.tt-line .tt-gap {
		flex: none;
		white-space: pre;
	}
	.tt-line > .tt-own {
		flex: none;
		max-width: 100%;
	}
	.tt-line > .tt-head + .tt-own {
		max-width: calc(100% - var(--tt-min) - 0.35em);
	}

	/* Wrapping (.tt-wrap) needs no rules: plain inline text, so a line-clamp around it works.
	   With `cap` the parent part is shortened in the script. */

	/* 'phone': wraps on a phone, one line from the `sm` breakpoint on. */
	@media (width >= 40rem) {
		.tt-phone {
			display: flex;
			min-width: 0;
			max-width: 100%;
			align-items: baseline;
		}
		.tt-phone > .tt-head {
			display: contents;
		}
		.tt-phone .tt-parent,
		.tt-phone > .tt-own {
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}
		.tt-phone .tt-parent {
			flex: 0 1 auto;
			min-width: var(--tt-min);
		}
		.tt-phone .tt-colon,
		.tt-phone .tt-gap {
			flex: none;
			white-space: pre;
		}
		.tt-phone > .tt-own {
			flex: none;
			max-width: 100%;
		}
		.tt-phone > .tt-head + .tt-own {
			max-width: calc(100% - var(--tt-min) - 0.35em);
		}
	}
</style>
