/**
 * Bookings and the tasks they are for: make the work a subtask of its own, move it to another
 * task, take over what a booking says about its task. Each says what happened and can be undone.
 *
 * Offers for one job (the same title) stay together: apart they would no longer be compared.
 */
import {
	api,
	isRestricted,
	type Commission,
	type CommissionCreate,
	type Id,
	type Task,
	type TaskSummary
} from '$lib/api';
import { isOver } from '$lib/features/decisions/need';
import { t as core } from '$lib/i18n/index.svelte';
import { currentProject } from '$lib/stores/projects.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { toast } from '$lib/stores/toasts.svelte';
import { sameJob, subtaskFor, taskDates } from './logic';
import { nextNote } from '$lib/features/task/repeat';
import { t } from './messages';
import { attempt, type CommissionData } from './store.svelte';

function tell(message: string, undo: () => Promise<unknown>, description?: string) {
	toast.success(message, {
		description,
		duration: description ? 6000 : undefined,
		action: { label: core('common.undo'), run: () => void attempt(undo()) }
	});
}

/** Remove a subtask made here, unless something has been put into it meanwhile. */
async function removeEmpty(id: Id): Promise<void> {
	const [x, bookings] = await Promise.all([api.tasks.get(id), api.commissions.list(id)]);
	const content =
		bookings.length +
		x.attachments.length +
		x.blocked_by_count +
		x.blocks_count +
		x.comment_count +
		x.open_decision_count +
		x.shopping_open_count;
	if (content > 0 || x.description) return;
	await api.tasks.remove(id);
	tasks.remove(id);
}

async function createSubtask(
	parent: TaskSummary,
	title: string,
	job: Parameters<typeof subtaskFor>[1]
): Promise<Task> {
	const data = subtaskFor(title, job, parent, currentProject.statuses);
	const sub = await api.tasks.create(parent.project_id, data);
	tasks.set(sub);
	return sub;
}

/** Make a booking's work a subtask of its task and put the booking (all offers for it) there. */
export async function makeSubtask(
	store: CommissionData,
	c: Commission,
	title: string
): Promise<boolean> {
	const parent = tasks.get(c.task_id);
	if (!parent) return false;
	const job = sameJob(c, store.ofTask(c.task_id));
	let sub: Task | undefined;
	try {
		sub = await createSubtask(parent, title, job);
		// The subtask carries the name now, so the booking needs none.
		await store.move(job, sub.id, () => '');
	} catch (e) {
		toast.error(e);
		// Not half of it: back to where they were, and no empty subtask left behind.
		if (sub) {
			const { id } = sub;
			await store
				.move(job, parent.id, (x) => x.title)
				.then(() => removeEmpty(id))
				.catch(() => {});
		}
		return false;
	}
	const { id, ref } = sub;
	tell(
		t('did.split', { title, ref }),
		async () => {
			await store.move(job, parent.id, (x) => x.title);
			await removeEmpty(id);
		},
		t('did.splitHint')
	);
	return true;
}

/** Plan a booking as a subtask of its own. Rejects like `store.add`, then without a subtask. */
export async function addAsSubtask(
	store: CommissionData,
	parent: TaskSummary,
	data: CommissionCreate & { title: string }
): Promise<void> {
	const job = {
		state: data.state ?? ('planned' as const),
		appointment_start: data.appointment_start ?? null,
		appointment_end: data.appointment_end ?? null
	};
	const sub = await createSubtask(parent, data.title, [job]);
	try {
		await store.add(sub.id, { ...data, title: '' }, { quiet: true });
	} catch (e) {
		await removeEmpty(sub.id).catch(() => {});
		throw e;
	}
	toast.success(t('did.split', { title: data.title, ref: sub.ref }), {
		description: t('did.splitHint'),
		duration: 6000
	});
}

export async function moveTo(
	store: CommissionData,
	c: Commission,
	target: TaskSummary
): Promise<boolean> {
	const from = c.task_id;
	const job = sameJob(c, store.ofTask(from));
	if (!(await attempt(store.move(job, target.id)))) return false;
	const p = { title: c.title, ref: target.ref, count: job.length };
	tell(t(c.title ? 'did.moved' : 'did.movedPlain', p), () => store.move(job, from));
	return true;
}

/** Tick the task off after its last booking; names what can go ahead now. */
export async function finishTask(task: TaskSummary): Promise<boolean> {
	const status = currentProject.statuses.find((s) => s.category === 'done');
	if (!status) return false;
	const { id, ref, status_id, status_category } = task;
	let saved: Task;
	try {
		saved = await tasks.update(
			id,
			{ status_id: status.id },
			{ status_id: status.id, status_category: status.category }
		);
	} catch (e) {
		toast.error(e);
		return false;
	}
	const freed = saved.blocks.filter(
		(x): x is TaskSummary => !isRestricted(x) && !x.blocked && !isOver(x)
	);
	tell(
		t('did.taskDone', { ref }),
		() => tasks.update(id, { status_id }, { status_id, status_category }),
		[
			nextNote(saved),
			freed.length ? t('did.freed', { list: freed.map((x) => x.title).join(', ') }) : null
		]
			.filter(Boolean)
			.join('. ') || undefined
	);
	return true;
}

/** Plan the task for the days of the appointment. */
export async function takeDates(task: TaskSummary, c: Commission): Promise<boolean> {
	const dates = taskDates(c);
	if (!dates) return false;
	const { id, ref, planned_start_date, due_date } = task;
	const set = (d: NonNullable<ReturnType<typeof taskDates>>) => tasks.update(id, d, d);
	if (!(await attempt(set(dates)))) return false;
	tell(t('did.dates', { ref }), () => set({ planned_start_date, due_date }));
	return true;
}
