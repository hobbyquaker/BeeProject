import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		'graph.hint':
			'An arrow leads from a task to what waits for it, a fork from a decision to what depends on it.',
		'graph.label': 'Dependency graph. Arrow keys go from task to task, plus and minus zoom.',
		'graph.showDone': 'Show finished tasks',
		'graph.zoomIn': 'Zoom in',
		'graph.zoomOut': 'Zoom out',
		'graph.fit': 'Fit to view',
		'graph.legend': 'Colours',
		'graph.others': 'Other projects',
		'graph.otherProject': 'From the project {name}',
		'graph.blocked': 'Still waiting for something',
		'graph.decision.open': 'Open decision',
		'graph.decision.decided': 'Decided',
		'graph.decision.elsewhere': 'A decision in {ref}',
		'graph.decision.facts': {
			one: '{count} task depends on it',
			other: '{count} tasks depend on it'
		},
		'graph.option.open': 'Option “{title}”, still possible',
		'graph.option.chosen': 'Option “{title}”, chosen',
		'graph.option.lost': 'Option “{title}”, not chosen',
		'graph.option.nothing': 'no task depends on it',
		'graph.option.more': { one: '+{count} more', other: '+{count} more' },
		'graph.decision.whole': 'Wait for it whatever is chosen',
		'graph.choose.title': 'Decide for “{title}”?',
		'graph.choose.yes': 'Decide',
		'graph.choose.possible': {
			one: '{count} task is needed then.',
			other: '{count} tasks are needed then.'
		},
		'graph.choose.lost': {
			one: '{count} task is not needed.',
			other: '{count} tasks are not needed.'
		},
		'graph.choose.free': {
			one: '{count} task no longer waits.',
			other: '{count} tasks no longer wait.'
		},
		'graph.choose.none': 'No task depends on this option.',
		'graph.choose.again': 'Open “{question}” again?',
		'graph.choose.againText': 'The tasks that depend on it wait for the decision again.',
		'graph.choose.againYes': 'Open again',
		'graph.choose.done': 'Decided: {title}',
		'graph.waitsFor': {
			zero: 'waits for nothing',
			one: 'waits for {count}',
			other: 'waits for {count}'
		},
		'graph.unblocks': {
			zero: 'nothing waits for it',
			one: '{count} waits for it',
			other: '{count} wait for it'
		},
		'graph.empty.title': 'Nothing depends on anything yet',
		'graph.empty.text':
			'Some things only work in the right order: first the pipes, then the tiles. Open a task and say what it waits for or which decision it depends on, and the picture appears here.',
		'graph.empty.open': 'No open dependencies',
		'graph.empty.openText':
			'No open task is waiting for another one. Finished tasks are hidden at the moment.',
		'graph.toBoard': 'Go to the board',
		'graph.count': { one: '{count} task', other: '{count} tasks' },
		'graph.focus.all': 'All tasks',
		'graph.focus.pick': 'Show the subtasks of one task',
		'graph.focus.button': 'Shown: {title}. Choose another task',
		'graph.focus.search': 'Search tasks with subtasks',
		'graph.focus.nothing': 'No task with subtasks matches.',
		'graph.focus.none': 'No task in this project has subtasks yet.',
		'graph.focus.only': 'Only {title}',
		'graph.focus.hint': 'The order of the subtasks. An arrow leads to what comes next.',
		'graph.focus.hintEdit':
			'The order of the subtasks. Drag from the dot of a card to the one that comes next.',
		'graph.focus.label':
			'Dependencies of the subtasks of {title}. Arrow keys go from task to task, plus and minus zoom.',
		'graph.focus.open': 'Open {title}',
		'graph.focus.missing': 'This task is not here',
		'graph.focus.missingText': 'It was deleted, or it belongs to another project.',
		'graph.focus.noSubtasks': '“{title}” has no subtasks yet',
		'graph.focus.noSubtasksText':
			'Break the task into steps, then put them in order here: what comes first, what has to wait.',
		'graph.focus.allDone': 'Everything in “{title}” is done',
		'graph.focus.allDoneText': 'Finished subtasks are hidden at the moment.',
		'graph.start.title': 'What comes first?',
		'graph.start.text':
			'Drag from the dot of a card to the one that comes next, and the order takes shape. Pressing the dot offers a list instead.',
		'graph.start.read': 'Nobody has put these subtasks in order yet.',
		'graph.loose': 'Without an order so far',
		'graph.outside': 'elsewhere',
		'graph.outside.parent': 'parent task',
		'graph.port': 'Drag to the task that comes next, or click to choose it',
		'graph.next': 'What comes after “{title}”?',
		'graph.drag': 'Drop it on the task that comes next',
		'graph.drag.ok': '“{to}” then waits for “{from}”',
		'graph.drag.linked': '“{to}” already waits for “{from}”',
		'graph.drag.cycle': '“{from}” already waits for “{to}”',
		'graph.linked': '“{to}” now waits for “{from}”',
		'graph.unlinked': '“{to}” no longer waits for “{from}”',
		'graph.unlink': 'Remove: “{to}” waits for “{from}”',
		'graph.cycle':
			'That would go round in circles: “{from}” already waits for “{to}”, directly or through other tasks.',
		'graph.forbidden': 'You can only read the project of “{to}”, so you cannot make it wait.'
	},
	de: {
		'graph.hint':
			'Ein Pfeil führt von einer Aufgabe zu dem, was auf sie wartet, eine Gabelung von einer Entscheidung zu dem, was an ihr hängt.',
		'graph.label':
			'Abhängigkeitsgraph. Pfeiltasten gehen von Aufgabe zu Aufgabe, Plus und Minus zoomen.',
		'graph.showDone': 'Erledigte zeigen',
		'graph.zoomIn': 'Vergrößern',
		'graph.zoomOut': 'Verkleinern',
		'graph.fit': 'Alles zeigen',
		'graph.legend': 'Farben',
		'graph.others': 'Andere Projekte',
		'graph.otherProject': 'Aus dem Projekt {name}',
		'graph.blocked': 'Wartet noch auf etwas',
		'graph.decision.open': 'Offene Entscheidung',
		'graph.decision.decided': 'Entschieden',
		'graph.decision.elsewhere': 'Eine Entscheidung in {ref}',
		'graph.decision.facts': {
			one: '{count} Aufgabe hängt daran',
			other: '{count} Aufgaben hängen daran'
		},
		'graph.option.open': 'Option „{title}“, noch möglich',
		'graph.option.chosen': 'Option „{title}“, gewählt',
		'graph.option.lost': 'Option „{title}“, nicht gewählt',
		'graph.option.nothing': 'keine Aufgabe hängt daran',
		'graph.option.more': { one: '+{count} weitere', other: '+{count} weitere' },
		'graph.decision.whole': 'Warten darauf, egal was gewählt wird',
		'graph.choose.title': 'Für „{title}“ entscheiden?',
		'graph.choose.yes': 'Entscheiden',
		'graph.choose.possible': {
			one: '{count} Aufgabe ist dann nötig.',
			other: '{count} Aufgaben sind dann nötig.'
		},
		'graph.choose.lost': { one: '{count} Aufgabe entfällt.', other: '{count} Aufgaben entfallen.' },
		'graph.choose.free': {
			one: '{count} Aufgabe wartet dann nicht mehr.',
			other: '{count} Aufgaben warten dann nicht mehr.'
		},
		'graph.choose.none': 'An dieser Option hängt keine Aufgabe.',
		'graph.choose.again': '„{question}“ wieder öffnen?',
		'graph.choose.againText':
			'Die Aufgaben, die daran hängen, warten dann wieder auf die Entscheidung.',
		'graph.choose.againYes': 'Wieder öffnen',
		'graph.choose.done': 'Entschieden: {title}',
		'graph.waitsFor': {
			zero: 'wartet auf nichts',
			one: 'wartet auf {count}',
			other: 'wartet auf {count}'
		},
		'graph.unblocks': {
			zero: 'nichts wartet darauf',
			one: '{count} wartet darauf',
			other: '{count} warten darauf'
		},
		'graph.empty.title': 'Noch hängt nichts voneinander ab',
		'graph.empty.text':
			'Manches geht nur der Reihe nach: erst die Rohre, dann die Fliesen. Öffne eine Aufgabe und sag, worauf sie wartet oder von welcher Entscheidung sie abhängt, dann entsteht hier das Bild dazu.',
		'graph.empty.open': 'Keine offenen Abhängigkeiten',
		'graph.empty.openText':
			'Keine offene Aufgabe wartet auf eine andere. Erledigte sind gerade ausgeblendet.',
		'graph.toBoard': 'Zum Board',
		'graph.count': { one: '{count} Aufgabe', other: '{count} Aufgaben' },
		'graph.focus.all': 'Alle Aufgaben',
		'graph.focus.pick': 'Teilaufgaben einer Aufgabe zeigen',
		'graph.focus.button': 'Gezeigt: {title}. Andere Aufgabe wählen',
		'graph.focus.search': 'Aufgaben mit Teilaufgaben suchen',
		'graph.focus.nothing': 'Keine Aufgabe mit Teilaufgaben passt dazu.',
		'graph.focus.none': 'In diesem Projekt hat noch keine Aufgabe Teilaufgaben.',
		'graph.focus.only': 'Nur {title}',
		'graph.focus.hint':
			'Die Reihenfolge der Teilaufgaben. Ein Pfeil führt zu dem, was danach kommt.',
		'graph.focus.hintEdit':
			'Die Reihenfolge der Teilaufgaben. Zieh vom Punkt einer Karte zu der, die danach kommt.',
		'graph.focus.label':
			'Abhängigkeiten der Teilaufgaben von {title}. Pfeiltasten gehen von Aufgabe zu Aufgabe, Plus und Minus zoomen.',
		'graph.focus.open': '{title} öffnen',
		'graph.focus.missing': 'Diese Aufgabe gibt es hier nicht',
		'graph.focus.missingText': 'Sie wurde gelöscht oder gehört zu einem anderen Projekt.',
		'graph.focus.noSubtasks': '„{title}“ hat noch keine Teilaufgaben',
		'graph.focus.noSubtasksText':
			'Teile die Aufgabe in Schritte auf und bring sie hier in eine Reihenfolge: was zuerst kommt und was warten muss.',
		'graph.focus.allDone': 'In „{title}“ ist alles erledigt',
		'graph.focus.allDoneText': 'Erledigte Teilaufgaben sind gerade ausgeblendet.',
		'graph.start.title': 'Was kommt zuerst?',
		'graph.start.text':
			'Zieh vom Punkt einer Karte zu der, die danach kommt, und die Reihenfolge entsteht. Ein Druck auf den Punkt zeigt stattdessen eine Liste.',
		'graph.start.read': 'Diese Teilaufgaben hat noch niemand in eine Reihenfolge gebracht.',
		'graph.loose': 'Noch ohne Reihenfolge',
		'graph.outside': 'außerhalb',
		'graph.outside.parent': 'Hauptaufgabe',
		'graph.port': 'Zur Aufgabe ziehen, die danach kommt, oder klicken und auswählen',
		'graph.next': 'Was kommt nach „{title}“?',
		'graph.drag': 'Auf die Aufgabe ziehen, die danach kommt',
		'graph.drag.ok': '„{to}“ wartet dann auf „{from}“',
		'graph.drag.linked': '„{to}“ wartet schon auf „{from}“',
		'graph.drag.cycle': '„{from}“ wartet schon auf „{to}“',
		'graph.linked': '„{to}“ wartet jetzt auf „{from}“',
		'graph.unlinked': '„{to}“ wartet nicht mehr auf „{from}“',
		'graph.unlink': 'Entfernen: „{to}“ wartet auf „{from}“',
		'graph.cycle':
			'Das ginge im Kreis: „{from}“ wartet schon auf „{to}“, direkt oder über andere Aufgaben.',
		'graph.forbidden':
			'Das Projekt von „{to}“ kannst du nur lesen, deshalb kannst du die Aufgabe nicht warten lassen.'
	}
});
