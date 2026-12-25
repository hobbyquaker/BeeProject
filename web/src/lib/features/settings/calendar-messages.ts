import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		title: 'Calendar',
		hint: 'See what is due, in every project, in the calendar on your phone or computer. You subscribe once; after that it keeps itself up to date.',
		create: 'Create calendar link',
		createHint: 'Then you add it to your calendar.',
		link: 'Your calendar link',
		secret:
			'Whoever has this link can see these dates, so keep it to yourself. It is only shown now: add it to all your devices, or copy it.',
		subscribe: 'Add to calendar',
		copy: 'Copy link',
		copied: 'Link copied',
		copyFailed: 'Copying did not work. Select the link and copy it by hand.',
		how: 'In other calendars, look for “Subscribe” or “Add from URL” and paste the link there. Google Calendar can only do that if BeeProject can be reached from the internet.',
		active: 'Your calendar link is set up',
		never: 'No calendar has used it yet.',
		used: 'Last used by a calendar: {when}.',
		renew: 'New link',
		renewHint:
			'You need a new link for another device, or if somebody else has got hold of this one. The old one then stops working.',
		renewTitle: 'Make a new link?',
		renewBody:
			'The link you have now stops working. Calendars that use it are not updated any more: remove the old subscription there and add the new link.',
		off: 'Turn off',
		offTitle: 'Turn off the calendar link?',
		offBody: 'Calendars that use it are not updated any more. You can make a new link at any time.',
		contents: 'What the calendar shows',
		all: 'Other people’s tasks, too',
		allHint:
			'Otherwise your tasks and those nobody has taken. Always only open ones with a due date.',
		appointments: 'Appointments with service providers',
		targets: 'Target dates of projects',
		delay:
			'Changes show up in the calendar with a delay. How long is up to the calendar; with Google it can take a day.'
	},
	de: {
		title: 'Kalender',
		hint: 'Sieh im Kalender auf deinem Handy oder Computer, was in allen Projekten ansteht. Du abonnierst ihn einmal, danach hält er sich selbst aktuell.',
		create: 'Kalender-Link erstellen',
		createHint: 'Den fügst du dann deinem Kalender hinzu.',
		link: 'Dein Kalender-Link',
		secret:
			'Wer diesen Link hat, sieht diese Termine. Behalte ihn also für dich. Er wird nur jetzt angezeigt: Füge ihn auf allen deinen Geräten hinzu oder kopiere ihn.',
		subscribe: 'Zum Kalender hinzufügen',
		copy: 'Link kopieren',
		copied: 'Link kopiert',
		copyFailed: 'Kopieren hat nicht geklappt. Markiere den Link und kopiere ihn von Hand.',
		how: 'In anderen Kalendern such nach „Abonnieren“ oder „Per URL hinzufügen“ und füge den Link dort ein. Google Kalender kann das nur, wenn BeeProject aus dem Internet erreichbar ist.',
		active: 'Dein Kalender-Link ist eingerichtet',
		never: 'Bisher hat ihn noch kein Kalender benutzt.',
		used: 'Zuletzt von einem Kalender benutzt: {when}.',
		renew: 'Neuer Link',
		renewHint:
			'Einen neuen brauchst du für ein weiteres Gerät, oder falls jemand anderes an diesen gekommen ist. Der alte gilt dann nicht mehr.',
		renewTitle: 'Neuen Link erstellen?',
		renewBody:
			'Der bisherige Link funktioniert dann nicht mehr. Kalender, die ihn benutzen, werden nicht mehr aktualisiert: Entferne dort das alte Abo und füge den neuen Link hinzu.',
		off: 'Abschalten',
		offTitle: 'Kalender-Link abschalten?',
		offBody:
			'Kalender, die ihn benutzen, werden nicht mehr aktualisiert. Du kannst jederzeit einen neuen erstellen.',
		contents: 'Das zeigt der Kalender',
		all: 'Auch Aufgaben von anderen',
		allHint:
			'Sonst deine Aufgaben und die, die noch niemand hat. Immer nur offene, die ein Fälligkeitsdatum haben.',
		appointments: 'Termine mit Dienstleistern',
		targets: 'Zieltermine der Projekte',
		delay:
			'Änderungen kommen im Kalender mit Verzögerung an. Wie lange es dauert, bestimmt der Kalender; bei Google kann es ein Tag sein.'
	}
});
