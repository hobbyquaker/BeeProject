/**
 * The history in words, and comments and history merged into one timeline.
 * The shapes of `data` per kind are listed in docs/api.md (Activity).
 */
import type { Activity, Comment, CommissionState, Priority, ShoppingState } from '$lib/api';
import { COMMISSION_STATES, PRIORITIES, SHOPPING_STATES } from '$lib/api';
import {
	formatClock,
	formatDate,
	formatMoney,
	formatNumber,
	t as core,
	type CoreKey
} from '$lib/i18n/index.svelte';
import { nameList } from '$lib/utils/assignees';
import { t } from './messages';
import { repeatText } from './repeat';

/** A piece of a sentence; `strong` ones are values (names, dates, titles). */
export interface Part {
	text: string;
	strong: boolean;
}

type Key = Parameters<typeof t>[0];
type Value = string | number | boolean | null | undefined;

const OPEN = '\u0001';
const CLOSE = '\u0002';

/** Translate, and keep track of where the values went. */
function sentence(
	key: Key,
	values: Record<string, string>,
	/** Already marked. */
	phrases: Record<string, string> = {}
): string {
	const marked: Record<string, string> = { ...phrases };
	for (const [k, v] of Object.entries(values)) marked[k] = OPEN + clean(v) + CLOSE;
	return t(key, marked);
}

/** A sentence about a booking: named by its title, else by who does it. */
function bookingSentence(key: Key, d: Activity['data'], values: Record<string, string>): string {
	const title = str(d.title);
	const contractor = str(d.contractor);
	const booking = title
		? sentence('booking.titled', { title })
		: contractor
			? sentence('booking.with', { contractor })
			: t('booking.plain');
	return sentence(key, values, { booking });
}

function clean(s: string): string {
	return s.replaceAll(OPEN, '').replaceAll(CLOSE, '');
}

function parts(text: string): Part[] {
	const out: Part[] = [];
	for (const [i, chunk] of text.split(OPEN).entries()) {
		if (i === 0) {
			if (chunk) out.push({ text: chunk, strong: false });
			continue;
		}
		const end = chunk.indexOf(CLOSE);
		out.push({ text: chunk.slice(0, end), strong: true });
		const rest = chunk.slice(end + 1);
		if (rest) out.push({ text: rest, strong: false });
	}
	return out;
}

const str = (v: unknown): string | null => (v === null || v === undefined ? null : String(v));

function date(v: unknown): string | null {
	const s = str(v);
	return s && /^\d{4}-\d{2}-\d{2}/.test(s) ? formatDate(s.slice(0, 10), 'medium') : s;
}

function priority(v: unknown): string {
	return PRIORITIES.includes(v as Priority) ? core(`priority.${v as Priority}`) : String(v ?? '–');
}

function fieldValue(field: string, v: Value, group: 'shopping' | 'commission', currency: string) {
	if (v === null || v === undefined || v === '') return null;
	if (field.endsWith('_cents')) return formatMoney(Number(v), currency);
	if (field === 'appointment_start_time' || field === 'appointment_end_time')
		return formatClock(String(v));
	if (field.startsWith('appointment_')) return date(v);
	if (field === 'quantity') return formatNumber(Number(v));
	if (field === 'paid') return core(v === true || v === 'true' ? 'common.yes' : 'common.no');
	if (field === 'state') {
		const known: readonly string[] = group === 'shopping' ? SHOPPING_STATES : COMMISSION_STATES;
		if (known.includes(String(v)))
			return core(
				(group === 'shopping'
					? `shoppingState.${v as ShoppingState}`
					: `commissionState.${v as CommissionState}`) as CoreKey
			);
	}
	return String(v);
}

const FIELDS = new Set([
	'name',
	'title',
	'state',
	'quantity',
	'unit_price_cents',
	'url',
	'vendor',
	'note',
	'contractor',
	'quote_cents',
	'final_cents',
	'paid',
	'payment_cents',
	'appointment_start',
	'appointment_end',
	'appointment_start_time',
	'appointment_end_time'
]);

function changeList(a: Happened, group: 'shopping' | 'commission', currency: string): string {
	return (a.data.changes ?? [])
		.map((c) => {
			const field = FIELDS.has(c.field) ? t(`f.${c.field}` as Key) : c.field;
			// A link is too long to read; which shop it leads to is said by the shop.
			const from = c.field === 'url' ? null : fieldValue(c.field, c.from, group, currency);
			const to = c.field === 'url' ? null : fieldValue(c.field, c.to, group, currency);
			if (c.field === 'note' || c.field === 'url')
				return c.field === 'url' && !c.to
					? t('change.cleared', { field })
					: t('change.edited', { field });
			// A payment whose amount stayed: its date or note was corrected.
			if (c.field === 'payment_cents' && from === to) return t('change.edited', { field });
			if (to === null) return t('change.cleared', { field });
			if (from === null || c.field === 'state' || c.field === 'paid')
				return t('change.set', { field, to });
			return t('change.changed', { field, from, to });
		})
		.join(', ');
}

/** A date or person that is set, changed or cleared: three different sentences. */
function setOrCleared(base: string, who: string, from: string | null, to: string | null): string {
	if (to === null) return sentence(`a.${base}_cleared` as Key, { who, from: from ?? '–' });
	if (from === null) return sentence(`a.${base}_set` as Key, { who, to });
	return sentence(`a.${base}_changed` as Key, { who, from, to });
}

const people = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : []);

/** Who came and who went; those who stayed are not worth a word. */
function assigneeSentence(who: string, before: string[], after: string[]): string {
	const added = after.filter((n) => !before.includes(n));
	const removed = before.filter((n) => !after.includes(n));
	const only = (names: string[]) => names.length === 1 && names[0] === who;
	if (only(added)) return sentence('a.assignee_self', { who });
	if (!added.length && only(removed)) return sentence('a.assignee_dropped', { who });
	const list = (names: string[]) => (names.length ? nameList(names) : null);
	return setOrCleared('assignee', who, list(removed), list(added));
}

/** What a sentence is made of; a notification has it too. */
export type Happened = Pick<Activity, 'kind' | 'data'> & { actor: Activity['actor'] | null };

/** One history entry as a sentence in the UI language. Unknown kinds still give a sentence. */
export function describe(a: Happened, currency = 'EUR'): Part[] {
	return parts(describeText(a, currency));
}

function describeText(a: Happened, currency: string): string {
	const who = a.actor?.name ?? t('activity.someone');
	const d = a.data ?? {};
	const from = str(d.from);
	const to = str(d.to);
	switch (a.kind) {
		case 'task_created': {
			const ref = str(d.repeats);
			return ref ? sentence('a.task_repeated', { who, ref }) : sentence('a.task_created', { who });
		}
		case 'repeat_changed':
			return setOrCleared('repeat', who, from && repeatText(from), to && repeatText(to));
		case 'description_changed':
		case 'comment_added':
			return sentence(`a.${a.kind}`, { who });
		case 'title_changed':
			return sentence('a.title_changed', { who, from: from ?? '–', to: to ?? '–' });
		case 'status_changed':
			if (d.automatic) return sentence('a.status_followed', { from: from ?? '–', to: to ?? '–' });
			return from
				? sentence('a.status_changed', { who, from, to: to ?? '–' })
				: sentence('a.status_set', { who, to: to ?? '–' });
		case 'priority_changed':
			return sentence('a.priority_changed', { who, from: priority(from), to: priority(to) });
		case 'assignee_changed':
			return assigneeSentence(who, people(d.from), people(d.to));
		case 'planned_start_changed':
			return setOrCleared('planned_start', who, date(from), date(to));
		case 'due_date_changed':
			return setOrCleared('due_date', who, date(from), date(to));
		case 'parent_changed':
			return setOrCleared('parent', who, from, to);
		case 'label_added':
		case 'label_removed':
			return sentence(`a.${a.kind}`, { who, label: str(d.label) ?? '–' });
		case 'dependency_added':
		case 'dependency_removed': {
			const change = a.kind === 'dependency_added' ? 'added' : 'removed';
			const waits = str(d.blocked_by);
			return waits
				? sentence(`a.waits_${change}`, { who, ref: waits })
				: sentence(`a.blocks_${change}`, { who, ref: str(d.blocks) ?? '–' });
		}
		case 'option_dependency_added':
		case 'option_dependency_removed': {
			const change = a.kind === 'option_dependency_added' ? 'added' : 'removed';
			const [question, option] = [str(d.question), str(d.option)];
			return question && option
				? sentence(`a.option_${change}`, { who, question, option })
				: sentence(`a.option_${change}_elsewhere`, { who, ref: str(d.decision_of) ?? '–' });
		}
		case 'decision_dependency_added':
		case 'decision_dependency_removed': {
			const change = a.kind === 'decision_dependency_added' ? 'added' : 'removed';
			const question = str(d.question);
			return question
				? sentence(`a.decision_waits_${change}`, { who, question })
				: sentence(`a.decision_waits_${change}_elsewhere`, { who, ref: str(d.decision_of) ?? '–' });
		}
		case 'subtask_added':
			return sentence('a.subtask_added', {
				who,
				ref: str(d.subtask) ?? '',
				title: str(d.title) ?? ''
			});
		case 'attachment_added':
			return sentence('a.attachment_added', { who, to: to ?? '–' });
		case 'attachment_removed':
			return sentence('a.attachment_removed', { who, from: from ?? '–' });
		case 'shopping_item_added':
		case 'shopping_item_removed':
			return sentence(`a.${a.kind}`, { who, name: d.name ?? '–' });
		case 'shopping_item_changed': {
			const name = d.name ?? '–';
			const only = d.changes?.length === 1 ? d.changes[0] : null;
			if (only?.field === 'state' && SHOPPING_STATES.includes(only.to as ShoppingState))
				return sentence(`a.shopping_${only.to as ShoppingState}`, { who, name });
			return sentence('a.shopping_item_changed', {
				who,
				name,
				changes: changeList(a, 'shopping', currency)
			});
		}
		case 'decision_added':
		case 'decision_removed':
		case 'decision_reopened':
			return sentence(`a.${a.kind}`, { who, question: d.question ?? '–' });
		case 'decision_decided':
			return from
				? sentence('a.decision_changed', { who, question: d.question ?? '–', from, to: to ?? '–' })
				: sentence('a.decision_decided', { who, question: d.question ?? '–', to: to ?? '–' });
		case 'commission_added': {
			const contractor = str(d.contractor);
			const title = str(d.title);
			if (!title)
				return contractor
					? bookingSentence('a.commission_added_to', d, { who })
					: sentence('a.commission_added_plain', { who });
			return contractor
				? sentence('a.commission_added_with', { who, title, contractor })
				: sentence('a.commission_added', { who, title });
		}
		case 'commission_removed':
			return bookingSentence('a.commission_removed', d, { who });
		case 'commission_moved':
			return bookingSentence(to ? 'a.commission_moved_to' : 'a.commission_moved_from', d, {
				who,
				ref: to ?? from ?? '–'
			});
		case 'commission_changed':
			return bookingSentence('a.commission_changed', d, {
				who,
				changes: changeList(a, 'commission', currency)
			});
		default:
			return sentence('a.other', { who });
	}
}

export type TimelineFilter = 'all' | 'comments' | 'history';
export type TimelineEntry =
	| { type: 'comment'; key: string; comment: Comment }
	| { type: 'changes'; key: string; items: Activity[] };

/** Edits that say nothing new when they follow each other closely. */
function repeats(a: Activity, b: Activity): boolean {
	return (
		a.kind === 'description_changed' &&
		b.kind === 'description_changed' &&
		a.actor?.id === b.actor?.id &&
		Date.parse(b.created_at) - Date.parse(a.created_at) < 3_600_000
	);
}

/**
 * Comments and changes by time. Changes between two comments form one entry, so a long run can be
 * folded. "Commented" is left out where the comment itself is shown.
 */
export function buildTimeline(
	comments: readonly Comment[],
	activity: readonly Activity[],
	filter: TimelineFilter
): TimelineEntry[] {
	type Item = { at: string; comment: Comment } | { at: string; change: Activity };
	const items: Item[] = [];
	if (filter !== 'comments')
		for (const change of activity)
			if (filter === 'history' || change.kind !== 'comment_added')
				items.push({ at: change.created_at, change });
	if (filter !== 'history')
		for (const comment of comments) items.push({ at: comment.created_at, comment });
	// Stable: what happened in the same second keeps the server's order.
	items.sort((a, b) => Date.parse(a.at) - Date.parse(b.at));

	const out: TimelineEntry[] = [];
	for (const item of items) {
		if ('comment' in item) {
			out.push({ type: 'comment', key: `c${item.comment.id}`, comment: item.comment });
			continue;
		}
		const last = out.at(-1);
		if (last?.type !== 'changes') {
			out.push({ type: 'changes', key: `a${item.change.id}`, items: [item.change] });
			continue;
		}
		const before = last.items.at(-1)!;
		if (repeats(before, item.change)) last.items[last.items.length - 1] = item.change;
		else last.items.push(item.change);
	}
	return out;
}

/** Fold a long run of changes: the first and the last ones stay, the middle is counted. */
export function foldChanges<T>(items: readonly T[], head = 1, tail = 2) {
	if (items.length <= head + tail + 1) return { head: [...items], hidden: 0, tail: [] as T[] };
	return {
		head: items.slice(0, head),
		hidden: items.length - head - tail,
		tail: items.slice(-tail)
	};
}
