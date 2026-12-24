/**
 * The keys that the views built before this registry handle themselves, for the cheat sheet only.
 * A view that registers a group `view:<name>` with `useShortcuts` replaces its entry here.
 */
import type { ProjectView } from '$lib/components/shell/nav';
import { t as core } from '$lib/i18n/index.svelte';
import { taskShortcuts } from '$lib/features/task/shortcuts';
import { t } from './messages';
import type { Shortcut, ShortcutGroup } from './registry.svelte';

const item = (keys: string, label: Parameters<typeof t>[0], or?: string[]): Shortcut => ({
	keys,
	or,
	label: () => t(label)
});

/** The task panel's own keys; it takes them before the view and before the global ones. */
export const panelKeys = (): ShortcutGroup => ({
	id: 'view:task-panel',
	title: () => t('panel'),
	hint: () => t('panel.hint'),
	items: taskShortcuts.map((s) => ({ keys: s.key, label: s.label }))
});

export function viewKeys(
	view: ProjectView | null,
	{ canEdit, reviewing = false }: { canEdit: boolean; reviewing?: boolean }
): ShortcutGroup | null {
	const space = t('key.space');
	const group = (name: string, hint: Parameters<typeof t>[0] | null, items: Shortcut[]) => ({
		id: `view:${name}`,
		title: () => core(`nav.${name}` as 'nav.board'),
		hint: hint ? () => t(hint) : undefined,
		items
	});
	switch (view) {
		case 'board':
			return group('board', 'board.hint', [
				item('← ↑ ↓ →', 'board.walk'),
				item(t('key.home'), 'board.ends', [t('key.end')]),
				item('Enter', 'open'),
				...(canEdit
					? [item(space, 'board.pickUp'), item('M', 'board.move'), item('N', 'board.add')]
					: [])
			]);
		case 'todo':
			return group('todo', 'todo.hint', [item('↑ ↓', 'todo.walk'), item('Enter', 'open')]);
		case 'graph':
			return group('graph', 'graph.hint', [
				item('← ↑ ↓ →', 'graph.walk'),
				item('Enter', 'open'),
				item('+', 'graph.zoom', ['-']),
				item('0', 'graph.fit')
			]);
		case 'timeline':
			return group('timeline', 'timeline.hint', [
				...(canEdit
					? [item('← →', 'timeline.day'), item(`${t('key.shift')} ← →`, 'timeline.week')]
					: []),
				item('Enter', 'open')
			]);
		case 'shopping':
			return canEdit ? group('shopping', 'shopping.hint', [item('↑ ↓', 'shopping.sort')]) : null;
		case 'decisions':
			if (!reviewing && !canEdit) return null;
			return group('decisions', 'decisions.hint', [
				item('1 – 9', 'decisions.pick', ['↑ ↓']),
				item('Enter', 'decisions.decide'),
				item('S', 'decisions.skip'),
				item('R', 'decisions.reason'),
				item(t('key.backspace'), 'decisions.back'),
				item('Esc', 'decisions.stop')
			]);
		case 'settings':
			return canEdit ? group('settings', 'settings.hint', [item('↑ ↓', 'settings.sort')]) : null;
		default:
			return null;
	}
}
