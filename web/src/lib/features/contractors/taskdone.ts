/**
 * Ticking a task off while somebody is booked for it, or its quotes are still open: is their work
 * done too, and should the quotes be marked as turned down (D-44)? Asked once, for all of the task
 * together: with both, the quotes are a box to tick below the question about the work.
 *
 * A task that repeats is followed by the next one when it is done (item 98): when that is planned for is
 * said here, too. Opening the task again takes it back, which the server does.
 *
 * Whatever gives a task another status here calls one of these two when the server has said yes:
 *
 *   const note = await afterStatus(before, after);   // the place has a toast of its own; put the note into it
 *   void settleStatus(before, after);                // it has none: a toast with undo appears if there is a note
 *
 * Both also know the way back: when the task is opened again in this tab, the bookings that were
 * done with it are booked again and its quotes are open again, unless somebody has touched them since.
 */
import { api, type Commission, type CommissionState, type Id, type TaskSummary } from '$lib/api';
import { confirmWith } from '$lib/components/ui';
import { i18n, t as core } from '$lib/i18n/index.svelte';
import { canEditIn, projectOf } from '$lib/stores/allProjects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { nextDay, nextNote } from '$lib/features/task/repeat';
import { formatPeriod, money, nameOf, names } from './format';
import { isOffer } from './logic';
import { providerMoment } from './provider';
import { t } from './messages';
import { memory } from './suggestions.svelte';

/** A booking that was changed with the tick, as saved, and the state it had. */
interface Changed {
	now: Commission;
	was: CommissionState;
}
/** The answers of this tab by task: what was asked about, and what was changed. */
const answers = new Map<Id, { asked: string[]; changed: Changed[] }>();

const keyOf = (c: Commission) => `${isOffer(c) ? 'quote' : 'work'}:${c.id}`;

/**
 * The status of a task was changed by hand from `before` to `after`. Resolves when the question,
 * if there is one, is answered: with what happened to the bookings and when a task that repeats is
 * planned for next, or `null`.
 */
export async function afterStatus(
	before: Pick<TaskSummary, 'status_category'>,
	after: TaskSummary
): Promise<string | null> {
	const [was, is] = [before.status_category === 'done', after.status_category === 'done'];
	if (is && !was) {
		const bookings = await ask(after);
		return [bookings, await planned(after)].filter(Boolean).join('. ') || null;
	}
	if (was && !is) await reopen(after.id);
	return null;
}

/** The same for places that say nothing about a tick themselves. */
export async function settleStatus(before: TaskSummary, after: TaskSummary): Promise<void> {
	const note = await afterStatus(before, after);
	if (!note) return;
	toast.success(t('did.taskDone', { ref: after.ref }), {
		description: note,
		duration: 6000,
		action: { label: core('common.undo'), run: () => void untick(before) }
	});
}

/** What is planned next, for the task or for the one that was done with its last subtask. */
async function planned(task: TaskSummary): Promise<string | null> {
	const now = tasks.get(task.id) ?? task;
	if (now.repeat_next) return nextNote(now);
	if (task.parent_id === null) return null;
	let parent = tasks.get(task.parent_id);
	// Still repeating: the news that it is done may be on its way.
	if (parent?.repeat && parent.subtask_done_count >= parent.subtask_count - 1)
		try {
			parent = await api.tasks.get(parent.id);
			tasks.set(parent);
		} catch {
			return null;
		}
	const date = parent && nextDay(parent);
	return date ? t('did.nextOf', { ref: parent!.ref, date }) : null;
}

async function ask(task: TaskSummary): Promise<string | null> {
	if (!task.commission_open_count || !canEditIn(task.project_id)) return null;
	let all: Commission[];
	try {
		all = await api.commissions.list(task.id);
	} catch {
		return null; // the task is done all the same, and the booking stays in the overview
	}
	// Ticked and unticked right away: nothing to ask.
	if (tasks.get(task.id)?.status_category !== 'done') return null;
	const open = all.filter((c) => !memory.has(keyOf(c)));
	const work = open.filter((c) => c.state === 'commissioned');
	const quotes = open.filter(isOffer);
	if (work.length + quotes.length === 0) return null;

	const { finish, turnDown } = await question(work, quotes, projectOf(task.project_id)!.currency);
	const answer = { asked: [...work, ...quotes].map(keyOf), changed: [] as Changed[] };
	answers.set(task.id, answer);
	if (!finish) work.map(keyOf).forEach(memory.add);
	if (!turnDown) quotes.map(keyOf).forEach(memory.add);
	const set = async (list: readonly Commission[], state: CommissionState) => {
		for (const c of list)
			answer.changed.push({ now: await api.commissions.update(c.id, { state }), was: c.state });
	};
	try {
		if (finish) await set(work, 'done');
		if (turnDown) await set(quotes, 'rejected');
	} catch (e) {
		toast.error(e);
	}
	const now = answer.changed.map((x) => x.now);
	const [done, rejected] = [
		now.filter((c) => c.state === 'done'),
		now.filter((c) => c.state === 'rejected')
	];
	return (
		[
			done.length ? t('did.done', { who: names(done) }) : '',
			rejected.length ? t('did.rejected', { who: names(rejected) }) : ''
		]
			.filter(Boolean)
			.join('. ') || null
	);
}

async function question(
	work: readonly Commission[],
	quotes: readonly Commission[],
	currency: string
): Promise<{ finish: boolean; turnDown: boolean }> {
	const list = new Intl.ListFormat(i18n.tag, { type: 'conjunction' }).format(
		quotes.map((c) => quoteText(c, currency))
	);
	if (work.length === 0) {
		const { ok } = await confirmWith({
			title:
				quotes.length > 1
					? t('along.quotes', { count: quotes.length })
					: t('along.quote', { who: nameOf(quotes[0]) }),
			body: t('along.quotesBody', { list }),
			confirmLabel: t('do.turn_down'),
			cancelLabel: t('along.keep')
		});
		return { finish: false, turnDown: ok };
	}
	const { ok, ticked } = await confirmWith({
		title: title(work),
		body: body(work),
		option: quotes.length ? t('along.option', { list }) : undefined,
		confirmLabel: t('do.confirm_done'),
		cancelLabel: t('along.no')
	});
	return { finish: ok, turnDown: ticked };
}

/** "Miller (quote: €900)". */
function quoteText(c: Commission, currency: string): string {
	const who = nameOf(c);
	if (c.state === 'requested') return t('along.asked', { who });
	if (c.quote_cents === null) return t('along.unpriced', { who });
	return t('along.priced', { who, money: money(c.quote_cents, currency) });
}

function title(open: readonly Commission[]): string {
	if (open.length > 1) return t('along.several', { count: open.length });
	const [c] = open;
	if (c.contractor) return t('along.who', { who: c.contractor.name });
	return c.title ? t('along.title', { title: c.title }) : t('along.plain');
}
function body(open: readonly Commission[]): string {
	const out: string[] = [];
	if (open.length > 1) out.push(t('along.names', { names: names(open) }));
	else if (open[0].contractor && open[0].title)
		out.push(t('along.about', { title: open[0].title }));
	const ahead = open.filter((c) => providerMoment(c) === 'ahead');
	if (ahead.length === 1)
		out.push(
			t('along.ahead', {
				date: formatPeriod(ahead[0].appointment_start!, ahead[0].appointment_end)
			})
		);
	else if (ahead.length > 1) out.push(t('along.aheadSeveral'));
	return out.join(' ') || t('along.open');
}

/** The tick was taken back, and with it the answer. */
async function reopen(taskId: Id): Promise<void> {
	const answer = answers.get(taskId);
	if (!answer) return;
	answers.delete(taskId);
	answer.asked.forEach(memory.remove);
	if (answer.changed.length === 0) return;
	const work: Commission[] = [];
	const quotes: Commission[] = [];
	try {
		const list = await api.commissions.list(taskId);
		for (const { now, was } of answer.changed) {
			// Paid, or the final amount entered meanwhile: then the work is done.
			if (list.find((x) => x.id === now.id)?.updated_at !== now.updated_at) continue;
			const c = await api.commissions.update(now.id, { state: was });
			(isOffer(c) ? quotes : work).push(c);
		}
	} catch (e) {
		toast.error(e);
	}
	const said = [
		work.length ? t('along.again', { count: work.length, who: nameOf(work[0]) }) : '',
		quotes.length ? t('along.quoteAgain', { count: quotes.length, who: nameOf(quotes[0]) }) : ''
	].filter(Boolean);
	if (said.length) toast.info(said.join('. '));
}

/** Put a task back to the status, and on the board to the place, it had before. */
async function untick(before: TaskSummary): Promise<void> {
	const now = tasks.get(before.id);
	if (now?.status_category !== 'done') return;
	const { id, status_id, status_category, position } = before;
	const back = tasks.patch(id, { status_id, status_category, position });
	try {
		if (before.parent_id === null && now.position !== position) {
			const next = tasks
				.inProject(before.project_id)
				.find(
					(x) =>
						x.id !== id &&
						x.parent_id === null &&
						x.status_id === status_id &&
						x.position > position
				);
			tasks.set(await api.tasks.move(id, { status_id, before_task_id: next?.id ?? null }));
		} else tasks.setDetail(await api.tasks.update(id, { status_id }));
	} catch (e) {
		back();
		toast.error(e);
		return;
	}
	await afterStatus(now, before);
}
