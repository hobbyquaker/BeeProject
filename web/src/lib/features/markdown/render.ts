/**
 * Markdown (GitHub flavour) to a safe DOM fragment.
 *
 * Two independent layers keep hostile text harmless:
 * 1. markdown-it runs with `html: false`: HTML in the source is shown as text. Only a few tags
 *    without attributes are let through (`<br>`, `<kbd>`, `<sub>`, `<sup>`, `<mark>`), and only
 *    http(s), mailto, tel and relative URLs become links or images.
 * 2. DOMPurify filters the result against a short allowlist, with the same URL rule.
 * The fragment goes into the page as DOM nodes, never through a second round of HTML parsing.
 */
import createDOMPurify, { type Config } from 'dompurify';
import MarkdownItConstructor, {
	type MarkdownIt,
	type StateCore,
	type StateInline,
	type Token
} from 'markdown-it';
import footnote from 'markdown-it-footnote';
import { matchMention, startsMention, type MentionName } from './mentions';
import { layoutTables } from './tables';

export interface RenderOptions {
	/** Names that count as mentions, from `mentionNames(people)`. */
	names?: readonly MentionName[];
	/** Marks mentions of this person. */
	meId?: number | null;
	/** Keys of the projects whose task refs become links ("BAD" for BAD-12). */
	projectKeys?: readonly string[];
	taskHref?: (ref: string) => string;
	/** Whether the task list checkboxes can be clicked. */
	interactive?: boolean;
	/** Makes footnote anchors unique when several texts are on one page. */
	docId?: string;
}

/** The only URLs that may become a link or an image. Everything without a scheme is relative. */
export function isSafeUrl(url: string): boolean {
	// Browsers ignore control characters and spaces inside a scheme ("java\nscript:").
	const clean = url.replace(/[\s\p{C}]/gu, '');
	const scheme = /^([^/?#]*?):/.exec(clean)?.[1].toLowerCase();
	return scheme === undefined || ['http', 'https', 'mailto', 'tel'].includes(scheme);
}

/** A page of this app (opens in the same tab), as opposed to other sites and uploaded files. */
export function isAppUrl(href: string): boolean {
	try {
		const url = new URL(href, window.location.href);
		return url.origin === window.location.origin && !/^\/(api|auth)\//.test(url.pathname);
	} catch {
		return false;
	}
}

function options(env: unknown): RenderOptions {
	return (env as { options?: RenderOptions })?.options ?? {};
}

const INLINE_TAG = /<(?:br\s*\/?|\/?(?:kbd|sub|sup|mark))>/iy;

function inlineTags(state: StateInline, silent: boolean): boolean {
	if (state.src.charCodeAt(state.pos) !== 0x3c) return false;
	INLINE_TAG.lastIndex = state.pos;
	const m = INLINE_TAG.exec(state.src);
	if (!m) return false;
	if (!silent) state.push('safe_html', '', 0).content = m[0].toLowerCase();
	state.pos += m[0].length;
	return true;
}

/** The box of a task list item; one without any text yet counts too. */
export const TASK_BOX = /^\[([ xX])\](?:\s+|$)/;

/** `- [ ] text`: remember the source line, so that a click can find its way back. */
function taskLists(state: StateCore) {
	const tokens = state.tokens;
	for (let i = 2; i < tokens.length; i++) {
		if (
			tokens[i].type !== 'inline' ||
			tokens[i - 1].type !== 'paragraph_open' ||
			tokens[i - 2].type !== 'list_item_open'
		)
			continue;
		const first = tokens[i].children?.[0];
		const m = first?.type === 'text' ? TASK_BOX.exec(tokens[i].content) : null;
		if (!first || !m || !/^\[[ xX]\]/.test(first.content)) continue;
		first.content = first.content.slice(3).trimStart();
		const box = new state.Token('task_checkbox', '', 0);
		box.meta = {
			line: tokens[i].map?.[0] ?? 0,
			checked: m[1] !== ' ',
			label: tokens[i].content.slice(m[0].length).split('\n')[0]
		};
		tokens[i].children!.unshift(box);
		tokens[i - 2].attrJoin('class', 'md-task');
	}
}

export const TASK_REF = /(?<![\p{L}\p{N}_\-/.@])([A-Z][A-Z0-9]{1,5})-\d+(?![\p{L}\p{N}_-])/gu;

/** Split a text at its mentions and task refs. */
function splitText(state: StateCore, token: Token, before: string): Token[] {
	const { names = [], projectKeys = [] } = options(state.env);
	const text = token.content;
	const hits: { from: number; to: number; make: () => Token }[] = [];
	if (names.length) {
		for (let at = text.indexOf('@'); at >= 0; at = text.indexOf('@', at + 1)) {
			if (!startsMention(before + text.slice(0, at))) continue;
			const m = matchMention(text.slice(at + 1), names);
			if (!m) continue;
			const to = at + 1 + m.length;
			hits.push({
				from: at,
				to,
				make: () => {
					const t = new state.Token('mention', '', 0);
					t.content = text.slice(at, to);
					t.meta = { id: m.person.id };
					return t;
				}
			});
		}
	}
	for (const m of text.matchAll(TASK_REF)) {
		if (!projectKeys.includes(m[1])) continue;
		if (m.index === 0 && /[\p{L}\p{N}_\-/.@]$/u.test(before)) continue;
		hits.push({
			from: m.index,
			to: m.index + m[0].length,
			make: () => {
				const t = new state.Token('task_ref', '', 0);
				t.content = m[0];
				return t;
			}
		});
	}
	if (!hits.length) return [token];
	hits.sort((a, b) => a.from - b.from);
	const out: Token[] = [];
	let pos = 0;
	const plain = (s: string) => {
		if (!s) return;
		const t = new state.Token('text', '', 0);
		t.content = s;
		out.push(t);
	};
	for (const hit of hits) {
		if (hit.from < pos) continue;
		plain(text.slice(pos, hit.from));
		out.push(hit.make());
		pos = hit.to;
	}
	plain(text.slice(pos));
	return out;
}

function refsAndMentions(state: StateCore) {
	for (const block of state.tokens) {
		if (block.type !== 'inline' || !block.children) continue;
		let depth = 0;
		let before = '';
		const out: Token[] = [];
		for (const token of block.children) {
			if (token.type === 'link_open') depth++;
			if (token.type === 'link_close') depth--;
			if (token.type === 'image') token.meta = { ...token.meta, linked: depth > 0 };
			if (token.type === 'text' && depth === 0) out.push(...splitText(state, token, before));
			else out.push(token);
			// Emphasis marks are empty here; what counts is the visible character before.
			if (token.type === 'text' || token.type === 'text_special') before = token.content || before;
			else if (!/^(em|strong|s)_/.test(token.type)) before = '';
		}
		block.children = out;
	}
}

/** Several images in a row become a gallery. */
function galleries(state: StateCore) {
	const tokens = state.tokens;
	for (let i = 1; i < tokens.length; i++) {
		if (tokens[i].type !== 'inline' || tokens[i - 1].type !== 'paragraph_open') continue;
		const kids = tokens[i].children ?? [];
		const images = kids.filter((k) => k.type === 'image');
		const rest = kids.filter(
			(k) =>
				k.type !== 'image' && k.type !== 'softbreak' && !(k.type === 'text' && !k.content.trim())
		);
		if (images.length < 2 || rest.length) continue;
		tokens[i].children = images;
		tokens[i - 1].attrJoin('class', 'md-gallery');
	}
}

/**
 * What the renderer and the WYSIWYG editor must agree on, so that the editor shows a text the way
 * the page will: no HTML but a few harmless tags, GitHub's rule for bare addresses, safe URLs only.
 */
export function createParser(): MarkdownIt {
	const md = new MarkdownItConstructor({ html: false, linkify: true, breaks: true });

	// Like GitHub: only addresses that start with http(s):// or www. are links by themselves.
	md.linkify.set({ fuzzyLink: false, fuzzyEmail: true });
	md.linkify.add('www.', {
		validate: (text, pos) =>
			/^[^\s<>"]*[^\s<>"'.,;:!?)\]}*_~]/.exec(text.slice(pos))?.[0].length ?? 0,
		normalize: (match) => {
			match.url = 'https://' + match.url;
		}
	});
	const normalizeLink = md.normalizeLink.bind(md);
	md.normalizeLink = (url) => normalizeLink(/^www\./i.test(url) ? 'https://' + url : url);
	md.validateLink = isSafeUrl;

	md.inline.ruler.before('html_inline', 'safe_html', inlineTags);
	return md;
}

function create(): MarkdownIt {
	const md = createParser();
	md.use(footnote);
	const esc = md.utils.escapeHtml;
	const rules = md.renderer.rules;

	md.core.ruler.after('inline', 'task_lists', taskLists);
	md.core.ruler.after('linkify', 'refs_mentions', refsAndMentions);
	md.core.ruler.push('galleries', galleries);

	rules.safe_html = (tokens, i) => tokens[i].content;
	rules.task_checkbox = (tokens, i, _o, env) => {
		const { line, checked, label } = tokens[i].meta as {
			line: number;
			checked: boolean;
			label: string;
		};
		return (
			`<input type="checkbox" class="md-check" data-line="${line}" aria-label="${esc(label)}"` +
			`${checked ? ' checked' : ''}${options(env).interactive ? '' : ' disabled'}>`
		);
	};
	rules.mention = (tokens, i, _o, env) => {
		const me = tokens[i].meta?.id === options(env).meId;
		return `<span class="md-mention${me ? ' md-mention-me' : ''}">${esc(tokens[i].content)}</span>`;
	};
	rules.task_ref = (tokens, i, _o, env) => {
		const ref = tokens[i].content;
		const href = options(env).taskHref?.(ref) ?? `/t/${ref}`;
		return `<a class="md-ref" href="${esc(href)}" data-ref="${esc(ref)}">${esc(ref)}</a>`;
	};
	rules.link_open = (tokens, i, o, _env, self) => {
		const href = String(tokens[i].attrGet('href') ?? '');
		if (!isAppUrl(href)) {
			tokens[i].attrSet('target', '_blank');
			tokens[i].attrSet('rel', 'noopener noreferrer');
		}
		return self.renderToken(tokens, i, o);
	};
	rules.image = (tokens, i, o, env, self) => {
		const token = tokens[i];
		const src = String(token.attrGet('src') ?? '');
		const alt = self.renderInlineAsText(token.children ?? [], o, env);
		// An upload on its way: the editor writes the image without an address until it is there.
		if (!src) return `<span class="md-pending">${esc(alt)}</span>`;
		const title = token.attrGet('title');
		const img =
			`<img src="${esc(src)}" alt="${esc(alt)}"${title ? ` title="${esc(String(title))}"` : ''}` +
			` loading="lazy" decoding="async" referrerpolicy="no-referrer">`;
		return token.meta?.linked ? img : `<button type="button" class="md-image">${img}</button>`;
	};
	const code = (content: string, lang: string) =>
		`<div class="md-code"><pre><code${lang ? ` data-lang="${esc(lang)}"` : ''}>${esc(content)}</code></pre></div>\n`;
	rules.fence = (tokens, i) =>
		code(tokens[i].content, tokens[i].info.trim().split(/\s+/)[0].toLowerCase().slice(0, 30));
	rules.code_block = (tokens, i) => code(tokens[i].content, '');
	rules.table_open = () => '<div class="md-table"><div class="md-scroll"><table>\n';
	rules.table_close = () => '</table></div></div>\n';
	rules.th_open = rules.td_open = (tokens, i) => {
		const align = /right|center/.exec(String(tokens[i].attrGet('style') ?? ''))?.[0];
		return `<${tokens[i].tag}${align ? ` class="md-${align}"` : ''}>`;
	};
	return md;
}

const CONFIG: Config & { RETURN_DOM_FRAGMENT: true } = {
	ALLOWED_TAGS: (
		'p br hr h1 h2 h3 h4 h5 h6 strong em s a img button span div ul ol li blockquote pre code ' +
		'table thead tbody tr th td input section sup sub kbd mark'
	).split(' '),
	ALLOWED_ATTR: (
		'href target rel title src alt loading decoding referrerpolicy type checked disabled class id ' +
		'start aria-label data-line data-ref data-lang'
	).split(' '),
	ALLOW_DATA_ATTR: false,
	ALLOW_ARIA_ATTR: false,
	RETURN_DOM_FRAGMENT: true
};

let purify: ReturnType<typeof createDOMPurify> | undefined;

/** The second layer on its own: whatever HTML comes in, only harmless nodes come out. */
export function sanitize(html: string): DocumentFragment {
	if (!purify) {
		purify = createDOMPurify(window);
		purify.addHook('uponSanitizeAttribute', (_node, data) => {
			if ((data.attrName === 'href' || data.attrName === 'src') && !isSafeUrl(data.attrValue))
				data.keepAttr = false;
		});
		purify.addHook('afterSanitizeAttributes', (node) => {
			// A new tab must never get a handle on this one; inputs are only ever checkboxes.
			if (node.getAttribute('target')) node.setAttribute('rel', 'noopener noreferrer');
			if (node.nodeName === 'INPUT') node.setAttribute('type', 'checkbox');
			if (node.nodeName === 'BUTTON') node.setAttribute('type', 'button');
		});
	}
	return purify.sanitize(html, CONFIG) ?? document.createDocumentFragment();
}

let md: MarkdownIt | undefined;

/** Render markdown to sanitised DOM nodes. */
export function renderMarkdown(source: string, opts: RenderOptions = {}): DocumentFragment {
	md ??= create();
	const content = sanitize(md.render(source, { options: opts, docId: opts.docId }));
	layoutTables(content);
	return content;
}

/** Flip the task list checkbox on this source line (0-based, from the box's `data-line`). */
export function toggleTask(source: string, line: number): string {
	// Keep the line ends as they are: split only at them, never normalise.
	const parts = source.split(/(\r\n|\r|\n)/);
	const at = line * 2;
	if (parts[at] === undefined) return source;
	parts[at] = parts[at].replace(/\[([ xX])\]/, (_m, c: string) => (c === ' ' ? '[x]' : '[ ]'));
	return parts.join('');
}
