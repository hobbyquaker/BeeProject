<script lang="ts">
	/**
	 * A line of a page's source in a comparison: words that came and went are marked, the marks of
	 * markdown step back, pictures are shown.
	 */
	import type { Attachment } from 'svelte/attachments';
	import type { Part } from './diff';
	import { t } from './messages';

	let { parts, tone }: { parts: readonly Part[]; tone?: 'add' | 'del' } = $props();

	const text = $derived(parts.map((p) => p.text).join(''));
	const heading = $derived(/^#{1,6}\s/.test(text));
	const picture = $derived(/^!\[[^\]]*\]\((\/api\/v1\/wiki\/media\/[^)\s]+)\)\s*$/.exec(text)?.[1]);
	const table = $derived(/^\s*\|/.test(text));

	/** Marks of markdown, to be shown quietly. */
	const MARKS =
		/(^\s*#{1,6}\s|^\s*(?:[-*+]|\d+\.)\s(?:\[[ xX]\]\s)?|^\s*>\s?|\*\*|~~|`|\]\([^)\s]*\)|!?\[|\||:?-{3,}:?)/;
	/** Plain text with quiet marks. Addresses only matter where they changed. */
	function styled(text: string, whole = false): Node[] {
		if (whole) text = text.replace(/\]\((?:\/wiki|\/api\/v1\/wiki\/media)\/[^)\s]*\)/g, ']');
		return text.split(new RegExp(MARKS.source, 'gm')).map((piece, i) => {
			if (i % 2 === 0) return document.createTextNode(piece);
			const mark = document.createElement('span');
			mark.className = 'text-subtle';
			mark.textContent = piece;
			return mark;
		});
	}
	const LOOK = {
		add: 'rounded-xs bg-success-soft px-0.5 text-success-text decoration-success/50 underline-offset-4',
		del: 'rounded-xs bg-danger-soft px-0.5 text-danger-text decoration-danger/60'
	};
	const heard = (text: string) => {
		const el = document.createElement('span');
		el.className = 'sr-only';
		el.textContent = text;
		return el;
	};

	/** Built by hand: every space counts here, and a template would add its own between the parts. */
	const line: Attachment<HTMLElement> = (el) => {
		el.replaceChildren(
			...parts.flatMap((part) => {
				if (part.kind === 'same') return styled(part.text, true);
				const change = document.createElement(part.kind === 'add' ? 'ins' : 'del');
				change.className = LOOK[part.kind];
				const said = t(part.kind === 'add' ? 'history.added' : 'history.removed');
				change.append(heard(`[${said}: `), ...styled(part.text), heard(']'));
				return [change];
			})
		);
	};
</script>

{#if picture}
	<img
		src={picture}
		alt=""
		loading="lazy"
		class="my-1 max-h-32 rounded-md border border-line {tone === 'del' ? 'opacity-60' : ''}"
	/>
{/if}
<div
	class="min-h-[1lh] text-[0.9375rem] leading-relaxed [overflow-wrap:anywhere] whitespace-pre-wrap {heading
		? 'font-semibold'
		: ''} {table ? 'tabular' : ''} {tone === 'del' ? 'text-muted' : ''}"
	{@attach line}
></div>
