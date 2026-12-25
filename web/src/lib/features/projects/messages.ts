/** Strings of the project overview, the "new project" dialog and the project settings. */
import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		// Overview
		'greet.morning': 'Good morning, {name}',
		'greet.day': 'Hello, {name}',
		'greet.evening': 'Good evening, {name}',
		'summary.projects': { one: '{count} project', other: '{count} projects' },
		'summary.nothingOpen': 'nothing left to do',
		'summary.nextDay': 'Next big day: {name}, {countdown}',
		'card.allDone': 'Nothing open',
		'card.members': 'People in this project',
		'card.settings': 'Settings of {name}',
		'archived.show': { one: 'Show archived ({count})', other: 'Show archived ({count})' },
		'archived.hide': 'Hide archived',
		'archived.title': 'Archived',
		'archived.restore': 'Bring back',
		'archived.restored': '“{name}” is back',

		// Welcome (no projects yet)
		'welcome.title': 'Welcome, {name}!',
		'welcome.body':
			'What are you up to? A project holds everything for one plan: what to do, what to buy, and what still has to be decided.',
		'welcome.home': 'Do up the house',
		'welcome.homeHint': 'Renovate the bathroom, build a terrace, move house',
		'welcome.homeName': 'Renovate the bathroom',
		'welcome.hobby': 'Follow a hobby',
		'welcome.hobbyHint': 'Garden, workshop, model railway, the old motorbike',
		'welcome.hobbyName': 'Garden & raised bed',
		'welcome.party': 'Plan a celebration',
		'welcome.partyHint': 'A wedding, a birthday, a summer party with a fixed day',
		'welcome.partyName': 'Our wedding',
		'welcome.other': 'Start something else',
		'welcome.shared': 'If someone adds you to their project, it shows up here by itself.',

		// New project
		'new.date': 'Is there a day it is all for?',
		'new.dateHint': 'The wedding, the move. You will see a countdown to it.',
		'new.dateCountdown': 'That is {countdown}.',

		// Duplicate a project
		'duplicate.action': 'Duplicate project',
		'duplicate.section': 'Duplicate',
		'duplicate.body':
			'Does it come round every year? Use this project as a template: the same tasks, all open again.',
		'duplicate.title': 'Duplicate “{name}”',
		'duplicate.description': 'A new project like this one, with everything open again.',
		'duplicate.copyName': '{name} (copy)',
		'duplicate.parts': 'What comes along',
		'duplicate.tasks': 'Tasks',
		'duplicate.tasksHint': 'With subtasks, descriptions, people and what waits for what',
		'duplicate.decisions': 'Decisions',
		'duplicate.decisionsHint': 'With their options, not yet decided',
		'duplicate.shopping': 'Shopping lists',
		'duplicate.shoppingHint': 'Nothing bought yet',
		'duplicate.members': 'People',
		'duplicate.not':
			'Columns, labels, colour and settings always come along. Comments, bookings and files stay behind, except pictures in descriptions.',
		'duplicate.move': 'Move the dates',
		'duplicate.moveHint': 'Otherwise the new project starts without dates',
		'duplicate.date': 'New target date',
		'duplicate.dateHint': 'It was {date}. All dates move by the same number of days.',
		'duplicate.submit': 'Duplicate',
		'card.actions': 'Actions for {name}',

		// Settings: general
		'settings.title': 'Project settings',
		'settings.scope': 'For everybody in “{name}”.',
		'tab.general': 'General',
		'tab.columns': 'Columns',
		'tab.labels': 'Labels',
		'tab.members': 'People',
		'tab.trash': 'Trash',
		'trash.title': 'Trash',
		'trash.body':
			'Deleted tasks stay here for 30 days, with everything that was on them. After that they are gone for good.',
		'trash.empty': 'The trash is empty',
		'trash.emptyHint': 'A task that is deleted by mistake can be brought back here.',
		'trash.by': 'Deleted by {name} {when}',
		'trash.when': 'Deleted {when}',
		'trash.subtasks': { one: 'with a subtask', other: 'with {count} subtasks' },
		'trash.left': { zero: 'goes today', one: '1 day left', other: '{count} days left' },
		'trash.restore': 'Restore',
		'trash.restoreName': 'Restore “{name}”',
		'trash.restored': '{ref} is back',
		'trash.show': 'Show',
		'trash.purge': 'Delete for good',
		'trash.purgeName': 'Delete “{name}” for good',
		'trash.purgeTitle': 'Delete “{name}” for good?',
		'trash.purgeBody': 'Its subtasks, comments, files and lists go with it. This cannot be undone.',
		'readonly.owner': 'Only owners can change this. You can look around.',
		'readonly.labels': 'You are a viewer in this project, so you can look but not change labels.',
		'general.title': 'About this project',
		'general.name': 'Name',
		'general.nameRequired': 'A project needs a name',
		'general.key': 'Short key',
		'general.keyHint': 'Tasks are called {key}-1, {key}-2, … It stays the same for good.',
		'general.description': 'Description',
		'general.descriptionPlaceholder':
			'What is it about? What should it look like in the end? Links, measurements, ideas …',
		'general.date': 'Target date',
		'general.dateHint': 'The day it is all for: the wedding, the move.',
		'general.currency': 'Currency',
		'general.currencyHint': 'For shopping lists and quotes. Amounts are not converted.',
		'color.title': 'Colour',
		'color.hint': 'Marks the project wherever several projects stand side by side.',
		'color.shared': '{color}. Also the colour of: {names}',
		'rules.title': 'Tasks',
		'rules.multiple': 'Several people per task',
		'rules.multipleHint':
			'Tasks can be given to more than one person. Switched off, every task is for one person only.',
		'rules.multipleKept': {
			one: '{count} open task has several people. They stay on it; nobody else can be added.',
			other: '{count} open tasks have several people. They stay on them; nobody else can be added.'
		},
		'general.unsaved': 'You have unsaved changes',
		'general.discard': 'Discard',
		'general.saved': 'Saved',
		'leave.title': 'Leave without saving?',
		'leave.body': 'Your changes to the project will be lost.',
		'leave.confirm': 'Leave',
		'archive.title': 'Archive',
		'archive.body':
			'Done, or on hold for a while? An archived project leaves the sidebar and the overview. Nothing is lost, and you can bring it back any time.',
		'archive.action': 'Archive project',
		'archive.done': '“{name}” is archived',
		'archive.isArchived': 'This project is archived',
		'archive.isArchivedBody': 'It is not in the sidebar, but everything in it is still here.',
		'delete.title': 'Delete',
		'delete.body':
			'Deletes the project with everything in it: tasks, comments, pictures, shopping lists. For everyone, and for good.',
		'delete.action': 'Delete project …',
		'delete.dialogTitle': 'Delete “{name}”?',
		'delete.dialogTasks': {
			zero: 'There are no tasks in it. This cannot be undone.',
			one: 'Its {count} task and everything attached to it will be gone. This cannot be undone.',
			other:
				'Its {count} tasks and everything attached to them will be gone. This cannot be undone.'
		},
		'delete.dialogArchive': 'If you only want it out of the way, archive it instead.',
		'delete.type': 'Type {key} to confirm',
		'delete.confirm': 'Delete for good',
		'delete.done': '“{name}” was deleted',

		// Settings: columns (statuses)
		'columns.title': 'Columns on the board',
		'columns.body':
			'The steps a task goes through, from left to right. Rename them, add your own, drag them into order.',
		'columns.kinds': 'What the kinds mean',
		'columns.kindsBody':
			'Name a column as you like. Its kind tells BeeProject what it means, for “Up next” and the timeline.',
		'kind.backlog': 'Ideas and things whose time has not come. “Up next” leaves them alone.',
		'kind.ready': 'Can be started. Shows up in “Up next”.',
		'kind.active': 'Someone is on it. The start is noted and the bar in the timeline begins.',
		'kind.done': 'Finished. Leaves “Up next” and frees the tasks that were waiting for it.',
		'columns.name': 'Name of the column',
		'columns.kind': 'Kind of “{name}”',
		'columns.color': 'Colour of “{name}”',
		'columns.move': 'Move “{name}”: drag, or press the up and down arrow keys',
		'columns.moved': '“{name}” is now column {position} of {count}',
		'columns.tasks': { zero: 'empty', one: '{count} task', other: '{count} tasks' },
		'columns.delete': 'Delete “{name}”',
		'columns.lastDone':
			'The last column for finished tasks has to stay. Add another one of the kind “Done” first.',
		'columns.new': 'New column',
		'columns.newPlaceholder': 'e.g. Waiting for delivery',
		'columns.newKind': 'Kind',
		'columns.newColor': 'Colour of the new column',
		'columns.add': 'Add column',
		'columns.deleteTitle': 'Delete “{name}”?',
		'columns.deleteEmpty': 'There are no tasks in this column.',
		'columns.deleteTasks': {
			one: 'There is {count} task in this column. Where should it go?',
			other: 'There are {count} tasks in this column. Where should they go?'
		},
		'columns.deleteSome': 'There are still tasks in this column. Where should they go?',
		'columns.moveTo': 'Move tasks to',
		'columns.moveToDone': 'They will count as done.',
		'columns.deleted': '“{name}” was deleted',
		'effect.title': 'Change what “{name}” means?',
		'effect.finish': {
			one: 'The {count} task in it will count as done.',
			other: 'The {count} tasks in it will count as done.'
		},
		'effect.reopen': {
			one: 'The {count} task in it will be open again and lose its completion date.',
			other: 'The {count} tasks in it will be open again and lose their completion dates.'
		},
		'effect.reset': {
			one: 'The {count} task in it will be open again and lose its start and completion dates.',
			other: 'The {count} tasks in it will be open again and lose their start and completion dates.'
		},
		'effect.unstart': {
			one: 'The {count} task in it will count as not started, and its start date is forgotten.',
			other:
				'The {count} tasks in it will count as not started, and their start dates are forgotten.'
		},
		'effect.start': {
			one: 'The {count} task in it will count as started now.',
			other: 'The {count} tasks in it will count as started now.'
		},
		'effect.confirm': 'Change it',

		// Settings: labels
		'labels.title': 'Labels',
		'labels.body':
			'For whatever you want to sort and filter by: rooms, trades, “needs a second pair of hands”.',
		'labels.name': 'Name of the label',
		'labels.color': 'Colour of “{name}”',
		'labels.used': { zero: 'not used', one: 'on {count} task', other: 'on {count} tasks' },
		'labels.delete': 'Delete “{name}”',
		'labels.deleteTitle': 'Delete the label “{name}”?',
		'labels.deleteBody': {
			zero: 'No task uses it.',
			one: 'It disappears from {count} task. The task itself stays.',
			other: 'It disappears from {count} tasks. The tasks themselves stay.'
		},
		'labels.new': 'New label',
		'labels.newPlaceholder': 'e.g. Electrics, Bathroom, Decoration',
		'labels.newColor': 'Colour of the new label',
		'labels.add': 'Add label',
		'labels.taken': 'There is already a label with this name',
		'labels.empty': 'No labels yet',
		'labels.emptyHint': 'Add the first one below.',

		// Settings: people
		'members.title': 'People in this project',
		'members.body': 'Everyone here can see the whole project.',
		'members.you': 'you',
		'members.role': 'Role of {name}',
		'members.remove': 'Remove {name}',
		'members.lastOwner':
			'A project needs an owner. Make someone else an owner before changing this.',
		'members.lastOwnerYou':
			'You are the only owner. Make someone else an owner before you step back or leave.',
		'members.roles': 'Who may do what',
		'role.owner': 'Everything, including these settings, the people and deleting the project.',
		'role.member': 'Work with everything in it: tasks, shopping lists, decisions, labels.',
		'role.viewer': 'Look, but not touch. Good for guests and the curious.',
		'members.add': 'Add someone',
		'members.pick': 'Choose a person',
		'members.newRole': 'Role',
		'members.addAction': 'Add',
		'members.added': '{name} is in',
		'members.nobodyLeft':
			'Everyone who uses this BeeProject is already in. New people appear here once they have signed in for the first time.',
		'members.addHint':
			'Someone is missing? They have to sign in to BeeProject once, then you find them here.',
		'members.removeTitle': 'Remove {name}?',
		'members.removeBody':
			'{name} will no longer see the project. Tasks assigned to them stay assigned.',
		'members.leaveTitle': 'Leave this project?',
		'members.leaveBody': 'You will no longer see it. Only another owner can add you again.',
		'members.leaveBodyMember': 'You will no longer see it. Only an owner can add you again.',
		'members.leave': 'Leave project',
		'members.left': 'You left “{name}”',
		'members.removed': '{name} was removed',
		'members.demoteTitle': 'Give up being an owner?',
		'members.demoteBody':
			'You will no longer be able to change these settings. Only another owner can undo that.',
		'members.demoteConfirm': 'Change my role',
		nameRequired: 'Please enter a name'
	},
	de: {
		'greet.morning': 'Guten Morgen, {name}',
		'greet.day': 'Hallo, {name}',
		'greet.evening': 'Guten Abend, {name}',
		'summary.projects': { one: '{count} Projekt', other: '{count} Projekte' },
		'summary.nothingOpen': 'nichts mehr zu tun',
		'summary.nextDay': 'Nächster großer Tag: {name}, {countdown}',
		'card.allDone': 'Nichts offen',
		'card.members': 'Leute in diesem Projekt',
		'card.settings': 'Einstellungen von {name}',
		'archived.show': { one: 'Archivierte zeigen ({count})', other: 'Archivierte zeigen ({count})' },
		'archived.hide': 'Archivierte ausblenden',
		'archived.title': 'Archiviert',
		'archived.restore': 'Zurückholen',
		'archived.restored': '„{name}“ ist wieder da',

		'welcome.title': 'Willkommen, {name}!',
		'welcome.body':
			'Was hast du vor? Ein Projekt sammelt alles für ein Vorhaben: was zu tun ist, was du kaufen musst und was noch zu entscheiden ist.',
		'welcome.home': 'Am Haus werkeln',
		'welcome.homeHint': 'Bad renovieren, Terrasse bauen, umziehen',
		'welcome.homeName': 'Badezimmer renovieren',
		'welcome.hobby': 'Einem Hobby nachgehen',
		'welcome.hobbyHint': 'Garten, Werkstatt, Modellbahn, das alte Motorrad',
		'welcome.hobbyName': 'Garten & Hochbeet',
		'welcome.party': 'Ein Fest planen',
		'welcome.partyHint': 'Hochzeit, Geburtstag, Sommerfest mit festem Termin',
		'welcome.partyName': 'Unsere Hochzeit',
		'welcome.other': 'Etwas anderes anfangen',
		'welcome.shared': 'Wenn dich jemand in ein Projekt aufnimmt, taucht es hier von selbst auf.',

		'new.date': 'Gibt es einen Tag, auf den alles zuläuft?',
		'new.dateHint': 'Die Hochzeit, der Umzug. Du siehst dann, wie lange es noch ist.',
		'new.dateCountdown': 'Das ist {countdown}.',

		'duplicate.action': 'Projekt duplizieren',
		'duplicate.section': 'Duplizieren',
		'duplicate.body':
			'Kommt das jedes Jahr wieder? Nimm dieses Projekt als Vorlage: dieselben Aufgaben, alle wieder offen.',
		'duplicate.title': '„{name}“ duplizieren',
		'duplicate.description': 'Ein neues Projekt wie dieses, in dem alles wieder offen ist.',
		'duplicate.copyName': '{name} (Kopie)',
		'duplicate.parts': 'Das kommt mit',
		'duplicate.tasks': 'Aufgaben',
		'duplicate.tasksHint': 'Mit Teilaufgaben, Beschreibungen, Personen und was worauf wartet',
		'duplicate.decisions': 'Entscheidungen',
		'duplicate.decisionsHint': 'Mit ihren Optionen, noch nicht entschieden',
		'duplicate.shopping': 'Einkaufslisten',
		'duplicate.shoppingHint': 'Noch nichts gekauft',
		'duplicate.members': 'Leute',
		'duplicate.not':
			'Spalten, Labels, Farbe und Einstellungen kommen immer mit. Kommentare, Beauftragungen und Dateien bleiben zurück, außer Bildern in Beschreibungen.',
		'duplicate.move': 'Termine verschieben',
		'duplicate.moveHint': 'Sonst fängt das neue Projekt ohne Termine an',
		'duplicate.date': 'Neues Zieldatum',
		'duplicate.dateHint': 'Bisher {date}. Alle Termine verschieben sich um gleich viele Tage.',
		'duplicate.submit': 'Duplizieren',
		'card.actions': 'Aktionen für {name}',

		'settings.title': 'Projekteinstellungen',
		'settings.scope': 'Für alle im Projekt „{name}“.',
		'tab.general': 'Allgemein',
		'tab.columns': 'Spalten',
		'tab.labels': 'Labels',
		'tab.members': 'Leute',
		'tab.trash': 'Papierkorb',
		'trash.title': 'Papierkorb',
		'trash.body':
			'Gelöschte Aufgaben bleiben 30 Tage hier, mit allem, was daran hing. Danach sind sie endgültig weg.',
		'trash.empty': 'Der Papierkorb ist leer',
		'trash.emptyHint': 'Eine versehentlich gelöschte Aufgabe lässt sich hier zurückholen.',
		'trash.by': 'Gelöscht von {name} {when}',
		'trash.when': 'Gelöscht {when}',
		'trash.subtasks': { one: 'mit einer Teilaufgabe', other: 'mit {count} Teilaufgaben' },
		'trash.left': { zero: 'heute zuletzt', one: 'noch 1 Tag', other: 'noch {count} Tage' },
		'trash.restore': 'Wiederherstellen',
		'trash.restoreName': '„{name}“ wiederherstellen',
		'trash.restored': '{ref} ist wieder da',
		'trash.show': 'Anzeigen',
		'trash.purge': 'Endgültig löschen',
		'trash.purgeName': '„{name}“ endgültig löschen',
		'trash.purgeTitle': '„{name}“ endgültig löschen?',
		'trash.purgeBody':
			'Teilaufgaben, Kommentare, Dateien und Listen gehen mit verloren. Das lässt sich nicht rückgängig machen.',
		'readonly.owner': 'Ändern können das nur Besitzer. Umsehen darfst du dich gern.',
		'readonly.labels':
			'Du bist in diesem Projekt Zuschauer und kannst Labels ansehen, aber nicht ändern.',
		'general.title': 'Über dieses Projekt',
		'general.name': 'Name',
		'general.nameRequired': 'Ein Projekt braucht einen Namen',
		'general.key': 'Kürzel',
		'general.keyHint': 'Aufgaben heißen {key}-1, {key}-2, … Das Kürzel bleibt für immer gleich.',
		'general.description': 'Beschreibung',
		'general.descriptionPlaceholder':
			'Worum geht es? Wie soll es am Ende aussehen? Links, Maße, Ideen …',
		'general.date': 'Zieldatum',
		'general.dateHint': 'Der Tag, auf den alles zuläuft: die Hochzeit, der Umzug.',
		'general.currency': 'Währung',
		'general.currencyHint': 'Für Einkaufslisten und Angebote. Beträge werden nicht umgerechnet.',
		'color.title': 'Farbe',
		'color.hint': 'Daran erkennt ihr das Projekt, wo mehrere nebeneinander stehen.',
		'color.shared': '{color}. Diese Farbe hat auch: {names}',
		'rules.title': 'Aufgaben',
		'rules.multiple': 'Mehrere Personen pro Aufgabe',
		'rules.multipleHint':
			'Eine Aufgabe kann mehreren Personen zugewiesen sein. Ausgeschaltet macht jede Aufgabe nur eine Person.',
		'rules.multipleKept': {
			one: '{count} offene Aufgabe hat mehrere Personen. Sie bleiben zugewiesen, es kommt nur niemand mehr dazu.',
			other:
				'{count} offene Aufgaben haben mehrere Personen. Sie bleiben zugewiesen, es kommt nur niemand mehr dazu.'
		},
		'general.unsaved': 'Du hast ungespeicherte Änderungen',
		'general.discard': 'Verwerfen',
		'general.saved': 'Gespeichert',
		'leave.title': 'Ohne Speichern verlassen?',
		'leave.body': 'Deine Änderungen am Projekt gehen verloren.',
		'leave.confirm': 'Verlassen',
		'archive.title': 'Archivieren',
		'archive.body':
			'Fertig, oder erstmal auf Eis? Ein archiviertes Projekt verschwindet aus Seitenleiste und Übersicht. Nichts geht verloren, und du kannst es jederzeit zurückholen.',
		'archive.action': 'Projekt archivieren',
		'archive.done': '„{name}“ ist archiviert',
		'archive.isArchived': 'Dieses Projekt ist archiviert',
		'archive.isArchivedBody': 'Es steht nicht in der Seitenleiste, aber alles darin ist noch da.',
		'delete.title': 'Löschen',
		'delete.body':
			'Löscht das Projekt mit allem darin: Aufgaben, Kommentare, Bilder, Einkaufslisten. Für alle und endgültig.',
		'delete.action': 'Projekt löschen …',
		'delete.dialogTitle': '„{name}“ löschen?',
		'delete.dialogTasks': {
			zero: 'Es sind keine Aufgaben darin. Das lässt sich nicht rückgängig machen.',
			one: '{count} Aufgabe und alles, was daran hängt, ist dann weg. Das lässt sich nicht rückgängig machen.',
			other:
				'{count} Aufgaben und alles, was daran hängt, sind dann weg. Das lässt sich nicht rückgängig machen.'
		},
		'delete.dialogArchive': 'Wenn es nur aus dem Weg soll, archiviere es lieber.',
		'delete.type': 'Tippe zur Bestätigung {key}',
		'delete.confirm': 'Endgültig löschen',
		'delete.done': '„{name}“ wurde gelöscht',

		'columns.title': 'Spalten auf dem Board',
		'columns.body':
			'Die Schritte, die eine Aufgabe durchläuft, von links nach rechts. Benenne sie um, ergänze eigene, zieh sie in deine Reihenfolge.',
		'columns.kinds': 'Was die Arten bedeuten',
		'columns.kindsBody':
			'Nenn eine Spalte, wie du magst. Ihre Art sagt BeeProject, was sie bedeutet, für „Als Nächstes“ und den Zeitplan.',
		'kind.backlog': 'Ideen und Dinge, die noch nicht dran sind. „Als Nächstes“ lässt sie in Ruhe.',
		'kind.ready': 'Kann losgehen. Steht in „Als Nächstes“.',
		'kind.active': 'Jemand ist dran. Der Start wird gemerkt, und der Balken im Zeitplan beginnt.',
		'kind.done':
			'Fertig. Verlässt „Als Nächstes“ und gibt Aufgaben frei, die darauf gewartet haben.',
		'columns.name': 'Name der Spalte',
		'columns.kind': 'Art von „{name}“',
		'columns.color': 'Farbe von „{name}“',
		'columns.move': '„{name}“ verschieben: ziehen oder Pfeiltasten hoch und runter',
		'columns.moved': '„{name}“ ist jetzt Spalte {position} von {count}',
		'columns.tasks': { zero: 'leer', one: '{count} Aufgabe', other: '{count} Aufgaben' },
		'columns.delete': '„{name}“ löschen',
		'columns.lastDone':
			'Die letzte Spalte für Erledigtes muss bleiben. Leg erst eine weitere der Art „Erledigt“ an.',
		'columns.new': 'Neue Spalte',
		'columns.newPlaceholder': 'z. B. Wartet auf Lieferung',
		'columns.newKind': 'Art',
		'columns.newColor': 'Farbe der neuen Spalte',
		'columns.add': 'Spalte hinzufügen',
		'columns.deleteTitle': '„{name}“ löschen?',
		'columns.deleteEmpty': 'In dieser Spalte liegen keine Aufgaben.',
		'columns.deleteTasks': {
			one: 'In dieser Spalte liegt {count} Aufgabe. Wohin damit?',
			other: 'In dieser Spalte liegen {count} Aufgaben. Wohin damit?'
		},
		'columns.deleteSome': 'In dieser Spalte liegen noch Aufgaben. Wohin damit?',
		'columns.moveTo': 'Aufgaben verschieben nach',
		'columns.moveToDone': 'Sie gelten dann als erledigt.',
		'columns.deleted': '„{name}“ wurde gelöscht',
		'effect.title': 'Bedeutung von „{name}“ ändern?',
		'effect.finish': {
			one: 'Die {count} Aufgabe darin gilt dann als erledigt.',
			other: 'Die {count} Aufgaben darin gelten dann als erledigt.'
		},
		'effect.reopen': {
			one: 'Die {count} Aufgabe darin ist dann wieder offen und verliert ihr Erledigt-Datum.',
			other: 'Die {count} Aufgaben darin sind dann wieder offen und verlieren ihr Erledigt-Datum.'
		},
		'effect.reset': {
			one: 'Die {count} Aufgabe darin ist dann wieder offen und verliert Start- und Erledigt-Datum.',
			other:
				'Die {count} Aufgaben darin sind dann wieder offen und verlieren Start- und Erledigt-Datum.'
		},
		'effect.unstart': {
			one: 'Die {count} Aufgabe darin gilt dann als nicht angefangen, ihr Start wird vergessen.',
			other:
				'Die {count} Aufgaben darin gelten dann als nicht angefangen, ihr Start wird vergessen.'
		},
		'effect.start': {
			one: 'Die {count} Aufgabe darin gilt dann als jetzt angefangen.',
			other: 'Die {count} Aufgaben darin gelten dann als jetzt angefangen.'
		},
		'effect.confirm': 'Ändern',

		'labels.title': 'Labels',
		'labels.body':
			'Für alles, wonach du sortieren und filtern willst: Räume, Gewerke, „brauche helfende Hände“.',
		'labels.name': 'Name des Labels',
		'labels.color': 'Farbe von „{name}“',
		'labels.used': {
			zero: 'nicht benutzt',
			one: 'an {count} Aufgabe',
			other: 'an {count} Aufgaben'
		},
		'labels.delete': '„{name}“ löschen',
		'labels.deleteTitle': 'Label „{name}“ löschen?',
		'labels.deleteBody': {
			zero: 'Keine Aufgabe benutzt es.',
			one: 'Es verschwindet von {count} Aufgabe. Die Aufgabe selbst bleibt.',
			other: 'Es verschwindet von {count} Aufgaben. Die Aufgaben selbst bleiben.'
		},
		'labels.new': 'Neues Label',
		'labels.newPlaceholder': 'z. B. Elektrik, Bad, Deko',
		'labels.newColor': 'Farbe des neuen Labels',
		'labels.add': 'Label hinzufügen',
		'labels.taken': 'Ein Label mit diesem Namen gibt es schon',
		'labels.empty': 'Noch keine Labels',
		'labels.emptyHint': 'Leg unten das erste an.',

		'members.title': 'Leute in diesem Projekt',
		'members.body': 'Alle hier können das ganze Projekt sehen.',
		'members.you': 'du',
		'members.role': 'Rolle von {name}',
		'members.remove': '{name} entfernen',
		'members.lastOwner':
			'Ein Projekt braucht einen Besitzer. Mach erst jemand anderen zum Besitzer.',
		'members.lastOwnerYou':
			'Du bist der einzige Besitzer. Mach erst jemand anderen dazu, bevor du abgibst oder gehst.',
		'members.roles': 'Wer darf was',
		'role.owner': 'Alles, auch diese Einstellungen, die Leute und das Projekt löschen.',
		'role.member': 'Mit allem arbeiten: Aufgaben, Einkaufslisten, Entscheidungen, Labels.',
		'role.viewer': 'Ansehen, aber nichts ändern. Gut für Gäste und Neugierige.',
		'members.add': 'Jemanden dazuholen',
		'members.pick': 'Person auswählen',
		'members.newRole': 'Rolle',
		'members.addAction': 'Hinzufügen',
		'members.added': '{name} ist dabei',
		'members.nobodyLeft':
			'Alle, die dieses BeeProject benutzen, sind schon dabei. Neue Leute tauchen hier auf, sobald sie sich zum ersten Mal angemeldet haben.',
		'members.addHint':
			'Fehlt jemand? Einmal bei BeeProject anmelden genügt, dann findest du die Person hier.',
		'members.removeTitle': '{name} entfernen?',
		'members.removeBody':
			'{name} sieht das Projekt dann nicht mehr. Zugewiesene Aufgaben bleiben zugewiesen.',
		'members.leaveTitle': 'Dieses Projekt verlassen?',
		'members.leaveBody':
			'Du siehst es dann nicht mehr. Nur ein anderer Besitzer kann dich wieder dazuholen.',
		'members.leaveBodyMember':
			'Du siehst es dann nicht mehr. Nur ein Besitzer kann dich wieder dazuholen.',
		'members.leave': 'Projekt verlassen',
		'members.left': 'Du hast „{name}“ verlassen',
		'members.removed': '{name} wurde entfernt',
		'members.demoteTitle': 'Nicht mehr Besitzer sein?',
		'members.demoteBody':
			'Du kannst diese Einstellungen dann nicht mehr ändern. Nur ein anderer Besitzer kann das zurücknehmen.',
		'members.demoteConfirm': 'Meine Rolle ändern',
		nameRequired: 'Bitte gib einen Namen ein'
	}
});
