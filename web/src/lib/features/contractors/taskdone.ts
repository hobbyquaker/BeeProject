/**
 * Ticking a task off while somebody is booked for it: is their work done too? Asked once, for all
 * bookings of the task together. Offers nobody has taken yet are left alone.
 *
 * Whatever gives a task another status here calls one of these two when the server has said yes:
 *
 *   const note = await afterStatus(before, after);   // the place has a toast of its own; put the note into it
 *   void settleStatus(before, after);                // it has none: a toast with undo appears if a booking changed
 *
 * Both also know the way back: when the task is opened again in this tab, the bookings that were
 * done with it are booked again, unless somebody has touched them since.
 */
import { api, type Commission, type Id, type TaskSummary } from '$lib/api';
import { confirm } from '$lib/components/ui';
import { t as core } from '$lib/i18n/index.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { formatPeriod, nameOf, names } from './format';
import { providerMoment } from './provider';
import { t } from './messages';
import { memory } from './suggestions.svelte';

/** The answers of this tab by task: what was asked about, and what was set to done (as saved). */
const answers = new Map<Id, { asked: string[]; done: Commission[] }>();

const keyOf = (c: Commission) => `work:${c.id}`;

/**
 * The status of a task was changed by hand from `before` to `after`. Resolves when the question,
 * if there is one, is answered: with what happened to the bookings, or `null`.
 */
export async function afterStatus(
	before: Pick<TaskSummary, 'status_category'>,
	after: TaskSummary
): Promise<string | null> {
	const [was, is] = [before.status_category === 'done', after.status_category === 'done'];
	if (is && !was) return ask(after);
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

async function ask(task: TaskSummary): Promise<string | null> {
	if (!task.commissioned || !currentProject.canEdit) return null;
	if (task.project_id !== currentProject.project?.id) return null;
	let open: Commission[];
	try {
		open = await api.commissions.list(task.id);
	} catch {
		return null; // the task is done all the same, and the booking stays in the overview
	}
	// Ticked and unticked right away: nothing to ask.
	if (tasks.get(task.id)?.status_category !== 'done') return null;
	open = open.filter((c) => c.state === 'commissioned' && !memory.has(keyOf(c)));
	if (open.length === 0) return null;

	const yes = await confirm({
		title: title(open),
		body: body(open),
		confirmLabel: t('do.confirm_done'),
		cancelLabel: t('along.no')
	});
	const answer = { asked: open.map(keyOf), done: [] as Commission[] };
	answers.set(task.id, answer);
	if (!yes) {
		answer.asked.forEach(memory.add);
		return null;
	}
	try {
		for (const c of open) answer.done.push(await api.commissions.update(c.id, { state: 'done' }));
	} catch (e) {
		toast.error(e);
	}
	return answer.done.length ? t('did.done', { who: names(answer.done) }) : null;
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
	if (answer.done.length === 0) return;
	const again: Commission[] = [];
	try {
		const now = await api.commissions.list(taskId);
		for (const c of answer.done) {
			// Paid, or the final amount entered meanwhile: then the work is done.
			if (now.find((x) => x.id === c.id)?.updated_at !== c.updated_at) continue;
			again.push(await api.commissions.update(c.id, { state: 'commissioned' }));
		}
	} catch (e) {
		toast.error(e);
	}
	if (again.length) toast.info(t('along.again', { count: again.length, who: nameOf(again[0]) }));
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
