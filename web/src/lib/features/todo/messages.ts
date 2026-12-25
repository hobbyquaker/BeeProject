import type { TaskLink } from '$lib/api';
import { ownStepText } from '$lib/features/contractors/provider';
import { defineMessages } from '$lib/i18n/index.svelte';
import type { Reason } from './logic';

export const t = defineMessages({
	en: {
		'todo.count': { one: '{count} task', other: '{count} tasks' },
		'todo.listLabel': 'What to do next, most important first',
		'todo.hero': 'Do this next',
		'todo.heroActive': 'In progress right now',
		'todo.then': 'After that',
		'todo.rank': 'Place {rank}',

		'todo.filter': 'Whose tasks',
		'todo.filter.all': 'All',
		'todo.filter.me': 'Mine',
		'todo.filter.unassigned': 'Unassigned',
		'todo.filter.person': 'Person',
		'todo.filter.personLabel': 'Show the tasks of one person',

		'todo.start': 'Start',
		'todo.startLabel': 'Start {ref}',
		'todo.done': 'Mark as done',
		'todo.openSubtasks': 'See the subtasks',
		'todo.doneLabel': 'Mark {ref} as done',
		'todo.assign': 'I’ll do it',
		'todo.assignLabel': 'Assign {ref} to me',

		'todo.toast.done': '{ref} is done. Nice work!',
		'todo.toast.freed': 'Now possible: {list}',
		'todo.toast.noStart': 'This project has no column for tasks in progress.',
		'todo.toast.noDone': 'This project has no column for finished tasks.',

		'reason.waiting.urgent': 'Urgent, because {ref} is waiting for it',
		'reason.waiting.high': 'Important, because {ref} is waiting for it',
		'reason.waiting.medium': 'Moved up, because {ref} is waiting for it',
		'reason.waiting.low': '{ref} is waiting for it',
		'reason.parent.urgent': 'Urgent, because it is part of {ref}',
		'reason.parent.high': 'Important, because it is part of {ref}',
		'reason.parent.medium': 'Moved up, because it is part of {ref}',
		'reason.parent.low': 'Part of {ref}',
		'reason.own.urgent': 'Urgent',
		'reason.own.high': 'High priority',
		'reason.parked': 'still under “{status}”, but others are waiting for it',
		'reason.due.late': { one: '{count} day overdue', other: '{count} days overdue' },
		'reason.due.today': 'due today',
		'reason.due.tomorrow': 'due tomorrow',
		'reason.due.soon': { one: 'due in {count} day', other: 'due in {count} days' },
		'reason.unblocks': { one: 'unblocks {count} task', other: 'unblocks {count} tasks' },
		'reason.started': 'already started',
		'reason.title': ' “{title}”',
		'reason.none': 'Nothing more pressing is open',

		'hint.decision': 'Decision open',
		'hint.shopping': { one: '{count} thing to buy', other: '{count} things to buy' },
		'hint.commission': { one: '{count} open booking', other: '{count} open bookings' },
		'hint.subtasks': '{done} of {total} subtasks done',

		'decide.title': 'To decide first',
		'decide.waiting': { one: '{count} task waits for this', other: '{count} tasks wait for this' },

		'waiting.title': 'Waiting for service providers',
		'waiting.hint': 'It is somebody else’s turn here.',
		'waiting.own': 'Still for you:',
		'waiting.appointment': 'Make an appointment',
		'waiting.money': '{money} still to be paid',
		'waiting.booking': 'Show the booking',
		'waiting.unblocks': {
			one: '{count} task can go ahead afterwards',
			other: '{count} tasks can go ahead afterwards'
		},
		'waiting.others': { one: '{count} task waits for it', other: '{count} tasks wait for it' },

		'blocked.title': 'Still waiting',
		'blocked.hint': 'These can go ahead as soon as something else is done.',
		'blocked.waitsFor': 'waits for',
		'blocked.decision': 'Decision: {question}',
		'blocked.more': { one: 'Show {count} more', other: 'Show {count} more' },

		'empty.done.title': 'All done!',
		'empty.done.text': 'Nothing is left to do here. Put your feet up, you have earned it.',
		'empty.new.title': 'What comes first?',
		'empty.new.text':
			'Write down what needs doing. BeeProject then tells you what to start with, and why.',
		'empty.ideas.title': 'Only ideas so far',
		'empty.ideas.text': {
			one: '{count} task is waiting for its turn. Move it to a “ready” column and it shows up here.',
			other:
				'{count} tasks are waiting for their turn. Move one to a “ready” column and it shows up here.'
		},
		'empty.deciding.title': 'First decide, then go on',
		'empty.deciding.text': 'Once the decision above is made, the next tasks show up here.',
		'empty.waiting.title': 'Everything is waiting for something',
		'empty.waiting.text': 'Nothing can start right now. Below you see what holds things up.',
		'empty.provider.title': 'It is somebody else’s turn',
		'empty.provider.text':
			'Nothing else can start right now. Below you see who you are waiting for, and what you can prepare.',
		'empty.me.title': 'Nothing on your plate',
		'empty.me.text': 'Nothing is waiting for you right now. Maybe someone could use a hand?',
		'empty.unassigned.title': 'Everything is taken',
		'empty.unassigned.text': 'No task that could go ahead is without someone looking after it.',
		'empty.person.title': 'Nothing for {name}',
		'empty.person.text': '{name} has no task that could go ahead right now.',
		'empty.showAll': 'Show all tasks',
		'empty.toBoard': 'Go to the board'
	},
	de: {
		'todo.count': { one: '{count} Aufgabe', other: '{count} Aufgaben' },
		'todo.listLabel': 'Was als Nächstes dran ist, das Wichtigste zuerst',
		'todo.hero': 'Das ist jetzt dran',
		'todo.heroActive': 'Läuft gerade',
		'todo.then': 'Danach',
		'todo.rank': 'Platz {rank}',

		'todo.filter': 'Wessen Aufgaben',
		'todo.filter.all': 'Alle',
		'todo.filter.me': 'Meine',
		'todo.filter.unassigned': 'Noch frei',
		'todo.filter.person': 'Person',
		'todo.filter.personLabel': 'Aufgaben einer Person zeigen',

		'todo.start': 'Anfangen',
		'todo.startLabel': '{ref} anfangen',
		'todo.done': 'Als erledigt markieren',
		'todo.openSubtasks': 'Teilaufgaben ansehen',
		'todo.doneLabel': '{ref} als erledigt markieren',
		'todo.assign': 'Ich mach’s',
		'todo.assignLabel': '{ref} mir zuweisen',

		'todo.toast.done': '{ref} ist erledigt. Gut gemacht!',
		'todo.toast.freed': 'Jetzt möglich: {list}',
		'todo.toast.noStart': 'Dieses Projekt hat keine Spalte für laufende Aufgaben.',
		'todo.toast.noDone': 'Dieses Projekt hat keine Spalte für erledigte Aufgaben.',

		'reason.waiting.urgent': 'Dringend, weil {ref} darauf wartet',
		'reason.waiting.high': 'Wichtig, weil {ref} darauf wartet',
		'reason.waiting.medium': 'Rückt vor, weil {ref} darauf wartet',
		'reason.waiting.low': '{ref} wartet darauf',
		'reason.parent.urgent': 'Dringend, weil es zu {ref} gehört',
		'reason.parent.high': 'Wichtig, weil es zu {ref} gehört',
		'reason.parent.medium': 'Rückt vor, weil es zu {ref} gehört',
		'reason.parent.low': 'Gehört zu {ref}',
		'reason.own.urgent': 'Dringend',
		'reason.own.high': 'Hohe Priorität',
		'reason.parked': 'steht noch auf „{status}“, aber andere warten darauf',
		'reason.due.late': {
			one: 'seit {count} Tag überfällig',
			other: 'seit {count} Tagen überfällig'
		},
		'reason.due.today': 'heute fällig',
		'reason.due.tomorrow': 'morgen fällig',
		'reason.due.soon': { one: 'in {count} Tag fällig', other: 'in {count} Tagen fällig' },
		'reason.unblocks': {
			one: 'macht den Weg frei für {count} Aufgabe',
			other: 'macht den Weg frei für {count} Aufgaben'
		},
		'reason.started': 'schon angefangen',
		'reason.title': ' „{title}“',
		'reason.none': 'Gerade ist nichts Dringenderes offen',

		'hint.decision': 'Entscheidung offen',
		'hint.shopping': { one: '{count} Sache zu kaufen', other: '{count} Sachen zu kaufen' },
		'hint.commission': {
			one: '{count} offene Beauftragung',
			other: '{count} offene Beauftragungen'
		},
		'hint.subtasks': '{done} von {total} Teilaufgaben erledigt',

		'decide.title': 'Erst entscheiden',
		'decide.waiting': {
			one: '{count} Aufgabe wartet darauf',
			other: '{count} Aufgaben warten darauf'
		},

		'waiting.title': 'Wartet auf Dienstleister',
		'waiting.hint': 'Hier ist gerade jemand anderes am Zug.',
		'waiting.own': 'Für dich noch:',
		'waiting.appointment': 'Termin ausmachen',
		'waiting.money': '{money} noch zu zahlen',
		'waiting.booking': 'Zur Beauftragung',
		'waiting.unblocks': {
			one: 'danach kann {count} Aufgabe weitergehen',
			other: 'danach können {count} Aufgaben weitergehen'
		},
		'waiting.others': {
			one: '{count} Aufgabe wartet darauf',
			other: '{count} Aufgaben warten darauf'
		},

		'blocked.title': 'Wartet noch',
		'blocked.hint': 'Hier geht es weiter, sobald etwas anderes erledigt ist.',
		'blocked.waitsFor': 'wartet auf',
		'blocked.decision': 'Entscheidung: {question}',
		'blocked.more': { one: '{count} weitere zeigen', other: '{count} weitere zeigen' },

		'empty.done.title': 'Alles erledigt!',
		'empty.done.text': 'Hier ist nichts mehr zu tun. Füße hoch, das hast du dir verdient.',
		'empty.new.title': 'Womit geht es los?',
		'empty.new.text':
			'Schreib auf, was zu tun ist. BeeProject sagt dir dann, womit du anfangen solltest und warum.',
		'empty.ideas.title': 'Bisher nur Ideen',
		'empty.ideas.text': {
			one: '{count} Aufgabe ist noch nicht so weit. Schieb sie in eine „Bereit“-Spalte, dann taucht sie hier auf.',
			other:
				'{count} Aufgaben sind noch nicht so weit. Schieb eine in eine „Bereit“-Spalte, dann taucht sie hier auf.'
		},
		'empty.deciding.title': 'Erst entscheiden, dann geht es weiter',
		'empty.deciding.text':
			'Sobald die Entscheidung oben gefallen ist, stehen hier die nächsten Aufgaben.',
		'empty.waiting.title': 'Alles wartet gerade auf etwas',
		'empty.waiting.text': 'Im Moment kann nichts losgehen. Unten siehst du, woran es hängt.',
		'empty.provider.title': 'Gerade sind andere am Zug',
		'empty.provider.text':
			'Sonst kann gerade nichts losgehen. Unten siehst du, auf wen du wartest und was du vorbereiten kannst.',
		'empty.me.title': 'Für dich ist gerade nichts dran',
		'empty.me.text': 'Auf dich wartet im Moment nichts. Vielleicht kannst du jemandem helfen?',
		'empty.unassigned.title': 'Alles vergeben',
		'empty.unassigned.text': 'Um jede Aufgabe, die losgehen kann, kümmert sich schon jemand.',
		'empty.person.title': 'Nichts für {name}',
		'empty.person.text': 'Für {name} gibt es gerade keine Aufgabe, die losgehen könnte.',
		'empty.showAll': 'Alle Aufgaben zeigen',
		'empty.toBoard': 'Zum Board'
	}
});

/** A reason in words. Where it names a task, `text` holds `{ref}` and `link` is that task. */
export interface ReasonText {
	text: string;
	link: TaskLink | null;
}

function dueText(days: number): string {
	if (days < 0) return t('reason.due.late', { count: -days });
	if (days === 0) return t('reason.due.today');
	if (days === 1) return t('reason.due.tomorrow');
	return t('reason.due.soon', { count: days });
}

/** `statusName`: the task's own column, for the reason "parked". */
export function reasonText(reason: Reason, statusName = ''): ReasonText {
	switch (reason.kind) {
		case 'booking':
			return { text: ownStepText(reason.action, reason.commission), link: null };
		case 'boosted':
			return { text: t(`reason.${reason.via}.${reason.priority}`), link: reason.by };
		case 'priority':
			return { text: t(`reason.own.${reason.priority}`), link: null };
		case 'parked':
			return { text: t('reason.parked', { status: statusName }), link: null };
		case 'due':
			return { text: dueText(reason.days), link: null };
		case 'unblocks':
			return { text: t('reason.unblocks', { count: reason.count }), link: null };
		case 'started':
			return { text: t('reason.started'), link: null };
	}
}
