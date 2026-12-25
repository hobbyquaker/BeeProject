import type { TaskSummary } from '$lib/api';
import { t } from './messages';

/** "3 of 19 checklist items done", for tooltips and screen readers; `null` without a checklist. */
export const checklistText = (
	task: Pick<TaskSummary, 'checklist_count' | 'checklist_done_count'>
): string | null =>
	task.checklist_count > 0
		? t('checklist.long', { done: task.checklist_done_count, count: task.checklist_count })
		: null;
