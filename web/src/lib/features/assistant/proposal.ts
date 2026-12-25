/**
 * A proposal in words: what will happen, grouped so that five new subtasks are one line and five
 * names, not five sentences.
 */
import type { FieldChange, FieldSource, Proposal, ProposalItem, ProposalTarget } from '$lib/api';
import {
	formatClock,
	formatDate,
	formatMoney,
	i18n,
	t as core,
	type CoreKey
} from '$lib/i18n/index.svelte';
import { repeatText } from '../task/repeat';
import { t } from './messages';

export interface Group {
	/** What happens to all of them, a whole sentence. */
	title: string;
	items: ProposalItem[];
	/** The items are named by the title already: only what belongs to them is listed. */
	single: boolean;
}

export const nameOf = (target: ProposalTarget | undefined): string =>
	target?.title || target?.ref || target?.path || '?';

function valueOf(item: ProposalItem, field: string): unknown {
	return item.fields?.find((f) => f.field === field)?.to;
}

/** What may stand in one line together: the same kind of thing at the same place. */
function groupKey(item: ProposalItem, index: number): string {
	switch (item.op) {
		case 'create_task':
		case 'add_shopping_item':
		case 'add_attachment':
			return `${item.op}/${item.project}/${item.target?.ref ?? item.target?.title ?? ''}`;
		default:
			return String(index);
	}
}

export function groups(items: readonly ProposalItem[]): Group[] {
	const out: Group[] = [];
	let last = '';
	items.forEach((item, i) => {
		const key = groupKey(item, i);
		if (key === last) out.at(-1)!.items.push(item);
		else out.push({ title: '', items: [item], single: false });
		last = key;
	});
	for (const g of out) {
		g.single = g.items.length === 1;
		g.title = sentence(g.items);
	}
	return out;
}

function sentence(items: readonly ProposalItem[]): string {
	const [item] = items;
	const count = items.length;
	const at = nameOf(item.target);
	const title = item.title ?? '';
	switch (item.op) {
		case 'create_task':
			if (item.target)
				return count > 1 ? t('do.subtasks', { count, at }) : t('do.subtask', { title, at });
			return count > 1
				? t('do.tasks', { count, at: item.project })
				: t('do.task', { title, at: item.project });
		case 'update_task': {
			const only = item.fields?.length === 1 && !item.texts?.length ? item.fields[0].field : '';
			if (only === 'done') return t('do.done', { at });
			return t('do.change', { at });
		}
		case 'add_dependency':
			return t('do.waits', { at, title: blocker(item) });
		case 'remove_dependency':
			return t('do.waitsNot', { at, title: blocker(item) });
		case 'add_option_dependency':
		case 'remove_option_dependency':
			return t(item.op === 'add_option_dependency' ? 'do.onlyIf' : 'do.onlyIfNot', {
				at,
				title: String(valueOf(item, 'option') ?? '?')
			});
		case 'add_decision_dependency':
		case 'remove_decision_dependency':
			return t(item.op === 'add_decision_dependency' ? 'do.waitsDecision' : 'do.waitsDecisionNot', {
				at,
				title: String(valueOf(item, 'question') ?? '?')
			});
		case 'add_shopping_item':
			return count > 1 ? t('do.items', { count, at }) : t('do.item', { title, at });
		case 'add_decision':
			return t('do.decision', { title, at });
		case 'add_booking': {
			const provider = valueOf(item, 'provider');
			if (provider) return t('do.booking', { at, title: String(provider) });
			return t('do.bookingOpen', { at });
		}
		case 'add_comment':
			return t('do.comment', { at });
		case 'add_attachment':
			return count > 1 ? t('do.files', { count, at }) : t('do.file', { title, at });
		case 'create_provider':
			return t('do.provider', { title });
		case 'update_provider':
			return t('do.providerChange', { at });
		case 'create_wiki_page':
			return t('do.page', { title });
		case 'update_wiki_page':
			return t('do.pageChange', { at });
		default:
			return title || at;
	}
}
/** "BAD-7 Painting": in a sentence the name says it. */
const blocker = (item: ProposalItem) =>
	String(valueOf(item, 'blocked_by') ?? '?')
		.trim()
		.replace(/^[A-Z][A-Z0-9]*-\d+\s+(?=\S)/, '');

/** Fields that are in the sentence already. */
const SAID: Partial<Record<ProposalItem['op'], readonly string[]>> = {
	add_dependency: ['blocked_by'],
	remove_dependency: ['blocked_by'],
	add_option_dependency: ['option'],
	remove_option_dependency: ['option'],
	add_decision_dependency: ['question'],
	remove_decision_dependency: ['question'],
	add_booking: ['provider'],
	update_task: ['done']
};
/** What is written with an item, without what its sentence says; an option and its price are one. */
export function details(item: ProposalItem): FieldChange[] {
	const out: FieldChange[] = [];
	for (const f of item.fields ?? []) {
		if (SAID[item.op]?.includes(f.field)) continue;
		const before = out.at(-1);
		if (f.field === 'option_price_cents' && before?.field === 'option')
			out[out.length - 1] = { field: 'option', to: { title: before.to, price_cents: f.to } };
		else out.push(f);
	}
	return out;
}

const FIELDS = [
	'title',
	'status',
	'done',
	'priority',
	'assignee',
	'planned_start_date',
	'due_date',
	'repeat',
	'labels',
	'description',
	'quantity',
	'unit_price_cents',
	'url',
	'file',
	'note',
	'context',
	'option',
	'question',
	'state',
	'quote_cents',
	'appointment_start',
	'appointment_end',
	'appointment_start_time',
	'appointment_end_time',
	'body',
	'comment',
	'name',
	'trade',
	'contact_person',
	'phone',
	'email',
	'website',
	'address'
] as const;
export function fieldName(field: string): string {
	const known = FIELDS.find((f) => f === field);
	// "option: Oak" is the text about one of the options.
	return known ? t(`field.${known}`) : field.replace(/^option: /, '');
}

/** A value as people write it; nothing is a dash. */
export function fieldValue(field: string, value: unknown, currency: string): string {
	if (field === 'repeat') return repeatText((value as string | null) ?? null);
	if (value === null || value === undefined || value === '') return '–';
	if (Array.isArray(value)) {
		if (!value.length) return '–';
		return value.map((v) => fieldValue(field, v, currency)).join(', ');
	}
	if (typeof value === 'object') {
		const { title, price_cents } = value as { title: string; price_cents: number };
		return `${title} (${formatMoney(price_cents, currency)})`;
	}
	if (typeof value === 'boolean') return t(value ? 'value.yes' : 'value.no');
	if (typeof value === 'number')
		return field.endsWith('_cents') ? formatMoney(value, currency) : value.toLocaleString(i18n.tag);
	if (/^\d{4}-\d{2}-\d{2}$/.test(value as string)) return formatDate(value as string);
	if (/^appointment_(start|end)_time$/.test(field)) return formatClock(value as string);
	if (field === 'priority') return core(`priority.${value as string}` as CoreKey);
	if (field === 'state') {
		const known = (['planned', 'requested', 'quoted', 'commissioned'] as const).find(
			(s) => s === value
		);
		if (known) return t(`booking.${known}`);
	}
	return String(value);
}

/** Where a detail comes from, in words; `link` is the page to look at. */
export function sourceText(source: FieldSource): { text: string; link: string | null } {
	const link = source.url && /^https?:\/\//i.test(source.url) ? source.url : null;
	switch (source.kind) {
		case 'own_site':
			return { text: t('source.own'), link };
		case 'web':
			return { text: t('source.web'), link };
		case 'person':
			return { text: t('source.person'), link: null };
		default:
			return { text: t('source.app'), link: null };
	}
}

/** Did this card write to the address book just now, or take something back there? */
export const touchesProviders = (p: Proposal): boolean =>
	(p.state === 'applied' || p.state === 'undone') && p.items.some((i) => /_provider$/.test(i.op));

/** Why an undo left something, in the page's language; the server's words are English. */
export function keptText(note = ''): string {
	if (/gone/.test(note)) return t('card.kept.gone');
	if (/used/.test(note)) return t('card.kept.used');
	if (/below/.test(note)) return t('card.kept.below');
	return t('card.kept.changed');
}

/** Where it stands, for the line above the buttons. */
export function stateText(p: Proposal): string {
	switch (p.state) {
		case 'applied':
			return t(p.auto ? 'card.auto' : 'card.applied');
		case 'discarded':
			return t('card.discarded');
		case 'undone':
			return t(p.items.some((i) => i.state === 'kept') ? 'card.partly' : 'card.undone');
		default:
			return p.ask ? t(`card.ask.${p.ask}`) : t('card.proposed');
	}
}
