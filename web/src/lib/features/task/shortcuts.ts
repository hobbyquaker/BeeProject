/** The keys that work while the task panel is open (also for the shortcut help, task 15). */
import type { Panel } from './panel.svelte';
import { t } from './messages';
import { followsSubtasks } from './status';

export interface TaskShortcut {
	key: string;
	label: () => string;
}

export const taskShortcuts: readonly TaskShortcut[] = [
	{ key: 'S', label: () => t('shortcut.status') },
	{ key: 'P', label: () => t('shortcut.priority') },
	{ key: 'A', label: () => t('shortcut.assignee') },
	{ key: 'I', label: () => t('shortcut.assignMe') },
	{ key: 'L', label: () => t('shortcut.labels') },
	{ key: 'D', label: () => t('shortcut.due') },
	{ key: 'E', label: () => t('shortcut.edit') },
	{ key: 'C', label: () => t('shortcut.comment') },
	{ key: 'W', label: () => t('shortcut.watch') }
];

/** True for keys meant for a field, a menu or another dialog. */
function taken(e: KeyboardEvent, root: HTMLElement): boolean {
	const el = e.target as HTMLElement | null;
	if (!el?.closest) return true;
	if (
		el.closest('input, textarea, select, [contenteditable="true"], [role="menu"], [role="listbox"]')
	)
		return true;
	// Focus on the page itself is fine; inside something that lies over the panel it is not.
	if (el !== document.body && !root.contains(el) && !el.contains(root)) return true;
	return document.querySelector('.bee-popover[data-state="open"]') !== null;
}

/** Run the shortcut of this key; true if there was one. */
export function runShortcut(
	e: KeyboardEvent,
	root: HTMLElement,
	panel: Panel,
	assignMe: () => void
): boolean {
	if (e.ctrlKey || e.metaKey || e.altKey || e.shiftKey || e.isComposing || e.repeat) return false;
	if (taken(e, root)) return false;
	const key = e.key.toLowerCase();
	// Watching is for everybody who sees the task.
	if (key === 'w') return (panel.menus.watch = true);
	if (!panel.canEdit) return false;
	switch (key) {
		case 's': {
			// On a row of the subtasks it means that one.
			const row = (e.target as Element).closest<HTMLElement>('[data-subtask]');
			if (row) panel.subtaskMenu = Number(row.dataset.subtask);
			else if (!panel.detail.task || followsSubtasks(panel.detail.task)) return false;
			else panel.menus.status = true;
			break;
		}
		case 'p':
			panel.menus.priority = true;
			break;
		case 'a':
			panel.menus.assignee = true;
			break;
		case 'l':
			panel.menus.labels = true;
			break;
		case 'd':
			panel.menus.due = true;
			break;
		case 'i':
			assignMe();
			break;
		case 'e':
			panel.editingDescription = true;
			break;
		case 'c':
			panel.composing = true;
			break;
		default:
			return false;
	}
	return true;
}
