/**
 * What is half-written about decisions, kept like the other drafts of a task (`task/drafts.ts`: in
 * the browser, per user and task, 30 days at most): a new decision, an option being added or
 * edited, a question being edited.
 */
import type { Id } from '$lib/api';
import { dropDraft as drop, keepDraft as keep, readDraft as read } from '$lib/features/task/drafts';

/** A decision that is being written. */
export interface DecisionDraft {
	question: string;
	context: string;
	withContext: boolean;
	options: { key: number; title: string; description: string; price: string; details: boolean }[];
}

export const emptyDraft = (): DecisionDraft => ({
	question: '',
	context: '',
	withContext: false,
	options: [1, 2].map((key) => ({ key, title: '', description: '', price: '', details: false }))
});

export const isEmptyDraft = (d: DecisionDraft): boolean =>
	!d.question.trim() &&
	!d.context.trim() &&
	d.options.every((o) => !o.title.trim() && !o.description.trim() && !o.price.trim());

const NEW = 'decision-new';

function parse(json: string): Record<string, unknown> | null {
	try {
		const value: unknown = JSON.parse(json);
		return value && typeof value === 'object' ? (value as Record<string, unknown>) : null;
	} catch {
		return null;
	}
}
const str = (v: unknown) => (typeof v === 'string' ? v : '');

export function draftOf(taskId: Id): DecisionDraft | undefined {
	const raw = parse(read(taskId, NEW)?.text ?? '');
	if (!raw || !Array.isArray(raw.options)) return undefined;
	const options = raw.options as (Record<string, unknown> | null)[];
	const draft: DecisionDraft = {
		question: str(raw.question),
		context: str(raw.context),
		withContext: raw.withContext === true,
		options: options.map((o, i) => ({
			key: i + 1,
			title: str(o?.title),
			description: str(o?.description),
			price: str(o?.price),
			details: o?.details === true
		}))
	};
	return isEmptyDraft(draft) ? undefined : draft;
}

export function keepDraft(taskId: Id, draft: DecisionDraft): void {
	if (isEmptyDraft(draft)) drop(taskId, NEW);
	else keep(taskId, NEW, JSON.stringify(draft));
}

export const dropDraft = (taskId: Id): void => drop(taskId, NEW);

// ---- Small forms: an option, a question ------------------------------------------------------

export const newOptionField = (decisionId: Id) => `option-new-${decisionId}`;
export const optionField = (optionId: Id) => `option-${optionId}`;
export const questionField = (decisionId: Id) => `decision-${decisionId}`;

export const hasFormDraft = (taskId: Id, field: string): boolean => read(taskId, field) !== null;

/** The texts of a form as they were left, and what they were before the editing began. */
export function readForm<T extends Record<string, string>>(
	taskId: Id,
	field: string,
	saved: T
): { values: T; base: T } | null {
	const draft = read(taskId, field);
	const values = parse(draft?.text ?? '');
	if (!draft || !values) return null;
	const base = parse(draft.base);
	const pick = (from: Record<string, unknown> | null) =>
		Object.fromEntries(
			Object.keys(saved).map((k) => [k, typeof from?.[k] === 'string' ? from[k] : saved[k]])
		) as T;
	return { values: pick(values), base: pick(base) };
}

export const keepForm = <T extends Record<string, string>>(
	taskId: Id,
	field: string,
	values: T,
	base: T
): void => keep(taskId, field, JSON.stringify(values), JSON.stringify(base));

export const dropForm = (taskId: Id, field: string): void => drop(taskId, field);
