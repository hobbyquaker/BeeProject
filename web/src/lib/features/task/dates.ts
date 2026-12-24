/** Rules around a task's planned start and due date. Dates are `YYYY-MM-DD`. */
import type { DateString } from '$lib/api';
import { addDays, daysBetween } from '$lib/utils/dates';

export interface Plan {
	planned_start_date: DateString | null;
	due_date: DateString | null;
}
export type PlanChange = Partial<Plan>;

/**
 * What to send when one of the two dates is set. The server refuses a planned start after the due
 * date, so the other one moves along by the same distance: the plan keeps its length.
 */
export function changeDate(plan: Plan, field: keyof Plan, value: DateString | null): PlanChange {
	const other = field === 'due_date' ? 'planned_start_date' : 'due_date';
	const change: PlanChange = { [field]: value };
	const next = { ...plan, ...change };
	const { planned_start_date: start, due_date: due } = next;
	if (!value || !start || !due || start <= due) return change;
	const old = plan[field];
	const span =
		old && plan.planned_start_date && plan.due_date
			? daysBetween(plan.planned_start_date, plan.due_date)
			: 0;
	change[other] = addDays(value, field === 'due_date' ? -span : span);
	return change;
}
