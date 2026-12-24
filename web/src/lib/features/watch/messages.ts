import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		watch: 'Watch',
		watching: 'Watching',
		title: 'Watch this task',
		'because.manual': 'You are watching this task.',
		'because.created': 'You are watching this task because you created it.',
		'because.assigned': 'You are watching this task because it was given to you.',
		'because.commented': 'You are watching this task because you commented on it.',
		'because.mentioned': 'You are watching this task because somebody mentioned you in it.',
		'because.project': 'You are watching this task because you watch the whole project.',
		meaning: 'You will be told when something changes here.',
		subtasks: 'Its subtasks are not included; each has its own “Watch”.',
		subtask: 'This is about this subtask only. Watching “{parent}” does not include it.',
		stop: 'Stop watching',
		off: 'You are not watching this task.',
		offHint: 'It stays that way until somebody gives you the task or mentions you.',
		watchers: 'Watching this task',
		you: '{name} (you)',
		nobody: 'Nobody is watching this task.',
		'project.watch': 'Watch project',
		'project.watching': 'Watching the project',
		'project.switch': 'Watch the whole project',
		'project.hint':
			'You will be told whenever something happens to any of its tasks, new ones too. That can be a lot; single tasks can be watched on their own.',
		'project.short': 'News about all of its tasks'
	},
	de: {
		watch: 'Beobachten',
		watching: 'Wird beobachtet',
		title: 'Diese Aufgabe beobachten',
		'because.manual': 'Du beobachtest diese Aufgabe.',
		'because.created': 'Du beobachtest diese Aufgabe, weil du sie angelegt hast.',
		'because.assigned': 'Du beobachtest diese Aufgabe, weil sie dir gegeben wurde.',
		'because.commented': 'Du beobachtest diese Aufgabe, weil du sie kommentiert hast.',
		'because.mentioned': 'Du beobachtest diese Aufgabe, weil dich jemand darin erwähnt hat.',
		'because.project': 'Du beobachtest diese Aufgabe, weil du das ganze Projekt beobachtest.',
		meaning: 'Du bekommst Bescheid, wenn sich hier etwas ändert.',
		subtasks: 'Die Teilaufgaben gehören nicht dazu; jede hat ihr eigenes „Beobachten“.',
		subtask:
			'Das gilt nur für diese Teilaufgabe. Wer „{parent}“ beobachtet, beobachtet sie nicht mit.',
		stop: 'Nicht mehr beobachten',
		off: 'Du beobachtest diese Aufgabe nicht.',
		offHint: 'Das bleibt so, bis dir jemand die Aufgabe gibt oder dich erwähnt.',
		watchers: 'Beobachten diese Aufgabe',
		you: '{name} (du)',
		nobody: 'Niemand beobachtet diese Aufgabe.',
		'project.watch': 'Projekt beobachten',
		'project.watching': 'Projekt wird beobachtet',
		'project.switch': 'Das ganze Projekt beobachten',
		'project.hint':
			'Du bekommst Bescheid, sobald sich an irgendeiner Aufgabe etwas tut, auch an neuen. Das kann viel werden; einzelne Aufgaben lassen sich auch für sich beobachten.',
		'project.short': 'Neues zu allen Aufgaben'
	}
});
