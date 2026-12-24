/** The board's own strings (shared ones come from `$lib/i18n`). */
import { defineMessages } from '$lib/i18n/index.svelte';

export const m = defineMessages({
	en: {
		'board.count': { one: '{count} task', other: '{count} tasks' },
		'board.countOf': '{shown} of {count}',
		'board.countCards': { one: '{count} card', other: '{count} cards' },
		'board.countSubtasks': { one: '{count} subtask', other: '{count} subtasks' },
		'board.view.label': 'Subtasks',
		'board.view.card': 'On the card',
		'board.view.own': 'Own cards',
		'board.view.hidden': 'Off',
		'board.rows.label': 'Subtasks of {ref}',
		'board.rows.more': '+ {count} more',
		'board.rows.moreDone': '+ {count} done',
		'board.rows.less': 'Show fewer',
		'board.rows.help':
			'Arrow keys move in the list, Space ticks it off, S changes the status, Escape goes back to the card.',
		'board.drop.status': 'Set to “{status}”',
		'board.drop.hint': 'Dragging a subtask only changes its status. Its order is set in its task.',
		'board.columns': 'Board columns',
		'board.column.count': { one: '{count} task', other: '{count} tasks' },
		'board.column.countOf': '{shown} of {count} tasks shown',
		'board.column.empty': 'Nothing here',
		'board.column.emptyFiltered': 'Nothing matches',
		'board.column.drop': 'Drop it here',

		'board.add': 'Add a task',
		'board.add.in': 'Add a task to “{status}”',
		'board.add.subtaskOf': 'New subtask of “{title}”',
		'board.add.placeholder': 'What needs doing?',
		'board.add.hint': 'creates · {esc} closes',
		'board.add.submit': 'Create task',
		'board.add.submitSubtask': 'Create subtask',
		'board.add.failed': 'The task could not be created',

		'board.empty.title': 'A fresh board',
		'board.empty.body':
			'Write down what needs doing, as roughly as you like. Sorting it into the columns comes later.',
		'board.empty.viewer': 'Nobody has written down a task here yet.',
		'board.empty.action': 'Write down the first task',
		'board.noMatch': 'No task matches these filters.',

		'board.filter.search': 'Filter tasks',
		'board.filter.searchPlaceholder': 'Filter…',
		'board.filter.clearSearch': 'Clear the text',
		'board.filter.people': 'Filter by person',
		'board.filter.person': 'Tasks of {name}',
		'board.filter.nobody': 'Tasks nobody has taken',
		'board.filter.mine': 'Mine',
		'board.filter.mineHint': 'Only the tasks you have taken',
		'board.filter.labels': 'Labels',
		'board.filter.noLabels': 'This project has no labels yet',
		'board.filter.priority': 'Priority',
		'board.filter.blocked': 'Blocked',
		'board.filter.blockedHint': 'Only tasks that wait for another one',
		'board.filter.clear': 'Clear filters',
		'board.filter.more': 'Filters',

		'board.card.open': 'Open {ref}',
		'board.card.menu': 'Actions for {ref}',
		'board.card.subtaskOf': 'Subtask of {task}',
		'board.card.done': 'done',
		'board.card.blocked': 'Waiting',
		'board.card.blockedBy': { one: 'Waits for {count} task', other: 'Waits for {count} tasks' },
		'board.card.waitsFor': 'Waits for',
		'board.card.taskWaitsFor': '“{title}” waits for',
		'board.card.due': 'Due {date}',
		'board.card.overdue': 'Overdue since {date}',
		'board.card.subtasks': '{done} of {count} subtasks done',
		'board.card.decisions': {
			one: '{count} decision still open',
			other: '{count} decisions still open'
		},
		'board.card.shopping': { one: '{count} thing to buy', other: '{count} things to buy' },
		'board.card.commissions': {
			one: '{count} booking in progress',
			other: '{count} bookings in progress'
		},
		'board.card.comments': { one: '{count} comment', other: '{count} comments' },
		'board.card.attachments': { one: '{count} attachment', other: '{count} attachments' },
		'board.card.assignee': 'taken by {name}',
		'board.card.moreLabels': '+{count}',

		'board.menu.open': 'Open',
		'board.menu.parent': '{title} · {done} of {count} done',
		'board.menu.openParent': 'Open the task',
		'board.menu.addSubtask': 'Add a subtask',
		'board.menu.addSibling': 'Add another subtask',
		'board.menu.graph': 'See dependencies',
		'board.menu.moveTo': 'Move to',
		'board.menu.setStatus': 'Set the status to',
		'board.statusFollows': 'The status follows from the subtasks',
		'board.menu.top': 'To the top of the column',
		'board.menu.bottom': 'To the bottom of the column',
		'board.menu.pickUp': 'Move with the arrow keys',

		'board.move.failed': 'The card could not be moved',
		'board.move.failedHint': 'It is back where it was.',

		'board.kbd.help':
			'Arrow keys move between cards. Space picks a card up to move it, Tab goes to the subtasks listed on the card, M opens the move menu, N adds a task to the column.',
		'board.kbd.pickedUp':
			'{ref} picked up. Arrow keys move it, Space drops it, Escape puts it back.',
		'board.kbd.pickedUpSubtask':
			'{ref} picked up. The left and right arrow keys change its status, Space drops it, Escape puts it back.',
		'board.kbd.droppedSubtask': '{ref} is now in {status}.',
		'board.kbd.movingSubtask': '← → change the status · Space drops · Esc cancels',
		'board.kbd.at': '{status}, place {index} of {count}',
		'board.kbd.dropped': '{ref} dropped in {status}, place {index} of {count}.',
		'board.kbd.cancelled': '{ref} is back where it was.',
		'board.kbd.moving': 'Arrow keys move · Space drops · Esc cancels'
	},
	de: {
		'board.count': { one: '{count} Aufgabe', other: '{count} Aufgaben' },
		'board.countOf': '{shown} von {count}',
		'board.countCards': { one: '{count} Karte', other: '{count} Karten' },
		'board.countSubtasks': { one: '{count} Teilaufgabe', other: '{count} Teilaufgaben' },
		'board.view.label': 'Teilaufgaben',
		'board.view.card': 'In der Karte',
		'board.view.own': 'Eigene Karten',
		'board.view.hidden': 'Aus',
		'board.rows.label': 'Teilaufgaben von {ref}',
		'board.rows.more': '+ {count} weitere',
		'board.rows.moreDone': '+ {count} erledigte',
		'board.rows.less': 'Weniger zeigen',
		'board.rows.help':
			'Mit den Pfeiltasten bewegst du dich in der Liste, die Leertaste hakt ab, S ändert den Status, Escape führt zurück zur Karte.',
		'board.drop.status': 'Auf „{status}“ setzen',
		'board.drop.hint':
			'Ziehen ändert bei Teilaufgaben nur den Status. Die Reihenfolge legst du in der Aufgabe fest.',
		'board.columns': 'Spalten des Boards',
		'board.column.count': { one: '{count} Aufgabe', other: '{count} Aufgaben' },
		'board.column.countOf': '{shown} von {count} Aufgaben sichtbar',
		'board.column.empty': 'Hier ist nichts',
		'board.column.emptyFiltered': 'Nichts passt',
		'board.column.drop': 'Hier ablegen',

		'board.add': 'Aufgabe hinzufügen',
		'board.add.in': 'Aufgabe in „{status}“ hinzufügen',
		'board.add.subtaskOf': 'Neue Teilaufgabe von „{title}“',
		'board.add.placeholder': 'Was ist zu tun?',
		'board.add.hint': 'legt an · {esc} schließt',
		'board.add.submit': 'Aufgabe anlegen',
		'board.add.submitSubtask': 'Teilaufgabe anlegen',
		'board.add.failed': 'Die Aufgabe konnte nicht angelegt werden',

		'board.empty.title': 'Ein frisches Board',
		'board.empty.body':
			'Schreib auf, was zu tun ist, ruhig erst mal grob. In die Spalten sortieren kannst du später.',
		'board.empty.viewer': 'Hier hat noch niemand eine Aufgabe aufgeschrieben.',
		'board.empty.action': 'Erste Aufgabe aufschreiben',
		'board.noMatch': 'Keine Aufgabe passt zu diesen Filtern.',

		'board.filter.search': 'Aufgaben filtern',
		'board.filter.searchPlaceholder': 'Filtern…',
		'board.filter.clearSearch': 'Text löschen',
		'board.filter.people': 'Nach Person filtern',
		'board.filter.person': 'Aufgaben von {name}',
		'board.filter.nobody': 'Aufgaben, die noch niemand übernommen hat',
		'board.filter.mine': 'Meine',
		'board.filter.mineHint': 'Nur die Aufgaben, die du übernommen hast',
		'board.filter.labels': 'Labels',
		'board.filter.noLabels': 'Dieses Projekt hat noch keine Labels',
		'board.filter.priority': 'Priorität',
		'board.filter.blocked': 'Blockiert',
		'board.filter.blockedHint': 'Nur Aufgaben, die auf eine andere warten',
		'board.filter.clear': 'Filter zurücksetzen',
		'board.filter.more': 'Filter',

		'board.card.open': '{ref} öffnen',
		'board.card.menu': 'Aktionen für {ref}',
		'board.card.subtaskOf': 'Teilaufgabe von {task}',
		'board.card.done': 'erledigt',
		'board.card.blocked': 'Wartet',
		'board.card.blockedBy': {
			one: 'Wartet auf {count} Aufgabe',
			other: 'Wartet auf {count} Aufgaben'
		},
		'board.card.waitsFor': 'Wartet auf',
		'board.card.taskWaitsFor': '„{title}“ wartet auf',
		'board.card.due': 'Fällig {date}',
		'board.card.overdue': 'Überfällig seit {date}',
		'board.card.subtasks': '{done} von {count} Teilaufgaben erledigt',
		'board.card.decisions': {
			one: '{count} Entscheidung noch offen',
			other: '{count} Entscheidungen noch offen'
		},
		'board.card.shopping': { one: '{count} Sache zu kaufen', other: '{count} Sachen zu kaufen' },
		'board.card.commissions': {
			one: '{count} Beauftragung läuft',
			other: '{count} Beauftragungen laufen'
		},
		'board.card.comments': { one: '{count} Kommentar', other: '{count} Kommentare' },
		'board.card.attachments': { one: '{count} Anhang', other: '{count} Anhänge' },
		'board.card.assignee': 'übernommen von {name}',
		'board.card.moreLabels': '+{count}',

		'board.menu.open': 'Öffnen',
		'board.menu.parent': '{title} · {done} von {count} erledigt',
		'board.menu.openParent': 'Aufgabe öffnen',
		'board.menu.addSubtask': 'Teilaufgabe hinzufügen',
		'board.menu.addSibling': 'Weitere Teilaufgabe hinzufügen',
		'board.menu.graph': 'Abhängigkeiten ansehen',
		'board.menu.moveTo': 'Verschieben nach',
		'board.menu.setStatus': 'Status ändern auf',
		'board.statusFollows': 'Der Status ergibt sich aus den Teilaufgaben',
		'board.menu.top': 'Ganz nach oben in der Spalte',
		'board.menu.bottom': 'Ganz nach unten in der Spalte',
		'board.menu.pickUp': 'Mit den Pfeiltasten verschieben',

		'board.move.failed': 'Die Karte konnte nicht verschoben werden',
		'board.move.failedHint': 'Sie ist wieder da, wo sie war.',

		'board.kbd.help':
			'Mit den Pfeiltasten wechselst du zwischen den Karten. Die Leertaste nimmt eine Karte zum Verschieben auf, Tab führt zu den Teilaufgaben in der Karte, M öffnet das Verschieben-Menü, N legt eine Aufgabe in der Spalte an.',
		'board.kbd.pickedUp':
			'{ref} aufgenommen. Pfeiltasten verschieben, Leertaste legt ab, Escape legt zurück.',
		'board.kbd.pickedUpSubtask':
			'{ref} aufgenommen. Die Pfeiltasten links und rechts ändern den Status, Leertaste legt ab, Escape legt zurück.',
		'board.kbd.droppedSubtask': '{ref} ist jetzt in {status}.',
		'board.kbd.movingSubtask': '← → ändern den Status · Leertaste legt ab · Esc bricht ab',
		'board.kbd.at': '{status}, Platz {index} von {count}',
		'board.kbd.dropped': '{ref} abgelegt in {status}, Platz {index} von {count}.',
		'board.kbd.cancelled': '{ref} ist wieder da, wo sie war.',
		'board.kbd.moving': 'Pfeiltasten verschieben · Leertaste legt ab · Esc bricht ab'
	}
});
