import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		title: 'Your settings',
		scope: 'Only for you, in every project.',
		menuHint: 'Notifications, e-mail, language',
		'nav.profile': 'Profile and sign-in',

		'profile.title': 'Profile',
		'profile.picture': 'Change picture',
		'profile.source': 'Name and e-mail address come from your sign-in and are changed there.',

		'look.title': 'Appearance and language',
		'look.theme': 'Appearance',
		'look.themeHint': 'On this device. “System” follows the device, for example at night.',
		'look.language': 'Language',
		'look.languageHint': 'E-mails come in this language too.',
		'look.mailLanguage': 'Your e-mails come in {language}.',
		'look.mailLanguageFix': 'Use {language} for them too',
		'look.timezone': 'Time zone',
		'look.timezoneHint': 'So that the summary arrives at the right hour.',
		'look.timezoneDevice': 'This device is on {zone} time.',
		'look.timezoneFix': 'Use it',
		'look.timezoneSearch': 'Search for a city',
		'look.timezoneNone': 'No such city. Try a larger one nearby.',

		'notify.title': 'Notifications',
		'notify.hint':
			'In BeeProject you always see everything under the bell. Here you choose what also comes to your devices or by e-mail.',
		'notify.default':
			'If you change nothing, that is fine: news arrives bundled by e-mail, and only what you have not read here yet.',
		'mail.unavailable':
			'This server cannot send e-mail yet. As soon as that is set up, what is chosen here applies.',
		'mail.noAddress':
			'Your sign-in did not give us an e-mail address, so nothing can be sent to you.',
		'mail.enabled': 'Send me e-mail',
		'mail.to': 'To {email}',
		'mail.off': 'No e-mail at all, no summary either.',
		'mail.test': 'Send a test e-mail',
		'mail.testSent': 'On its way to {email}. Not there in a few minutes? Look in the spam folder.',
		'mail.testFailed': 'That did not work.',
		'mail.testServer':
			'The mail server did not take the message or cannot be reached. Tell whoever runs BeeProject.',
		'mail.testSoon': 'One was sent a moment ago. Try again in a few seconds.',

		'delay.title': 'Collect e-mails for',
		'delay.0': 'Send at once',
		'delay.minutes': '{count} minutes',
		'delay.hours': { one: '{count} hour', other: '{count} hours' },
		'delay.hint0': 'Every notification comes as soon as it happens. That can be many e-mails.',
		'delay.hint':
			'What happens within {time} comes as one e-mail. What you have read here by then is left out.',

		'kinds.title': 'E-mail me when',
		'kind.assigned': 'somebody gives me a task',
		'kind.mentioned': 'somebody mentions me',
		'kind.commented': 'somebody comments on one of my tasks',
		'kind.unblocked': 'one of my tasks is no longer blocked',
		'kind.changed': 'a task I watch changes',
		'kind.changedHint':
			'You watch what you create, are given, comment on or are mentioned in, and what you choose to with “Watch”.',

		'digest.title': 'Summary by e-mail',
		'digest.hint': 'If you like: one e-mail with what is coming up for you.',
		'digest.how': 'How often',
		'digest.off': 'Never',
		'digest.daily': 'Daily',
		'digest.weekly': 'Weekly',
		'digest.weekday': 'Day',
		'digest.time': 'Time',
		'digest.clock': '{time}',
		'digest.everyDay': 'Every day at {time}, next {when}',
		'digest.everyWeek': 'Every {weekday} at {time}, next {when}',
		'digest.today': 'today.',
		'digest.tomorrow': 'tomorrow.',
		'digest.on': 'on {date}.',
		'digest.contains': 'This is in it',
		'digest.next': 'What is next for you, in every project',
		'digest.due': 'What is due soon or overdue',
		'digest.waiting': 'What you are waiting for',
		'digest.open': 'What there is to buy and to decide',
		'digest.news': 'What happened to the tasks you watch',
		'digest.empty': 'Nothing to report means no e-mail.',
		'preview.open': 'See a preview',
		'preview.title': 'Your summary, if it came now',
		'preview.empty': 'Nothing to report right now, so no e-mail would come.',

		'projects.title': 'Watch whole projects',
		'projects.hint':
			'You are told whenever something happens to any task of these projects. Without it you only hear about the tasks you watch.',
		'projects.none': 'You have no projects yet.',

		'sessions.title': 'Signed in',
		'sessions.here': 'This device',
		'sessions.hereHint': 'You stay signed in for 30 days.',
		'sessions.all': 'All devices',
		'sessions.allHint': 'If a phone got lost or you forgot to sign out somewhere.'
	},
	de: {
		title: 'Meine Einstellungen',
		scope: 'Nur für dich, in allen Projekten.',
		menuHint: 'Benachrichtigungen, E-Mail, Sprache',
		'nav.profile': 'Profil und Anmeldung',

		'profile.title': 'Profil',
		'profile.picture': 'Bild ändern',
		'profile.source':
			'Name und E-Mail-Adresse kommen aus deiner Anmeldung und werden dort geändert.',

		'look.title': 'Darstellung und Sprache',
		'look.theme': 'Darstellung',
		'look.themeHint':
			'Auf diesem Gerät. „System“ richtet sich nach dem Gerät, zum Beispiel nachts.',
		'look.language': 'Sprache',
		'look.languageHint': 'Auch die E-Mails kommen in dieser Sprache.',
		'look.mailLanguage': 'Deine E-Mails kommen auf {language}.',
		'look.mailLanguageFix': 'Auch dafür {language} nehmen',
		'look.timezone': 'Zeitzone',
		'look.timezoneHint': 'Damit die Zusammenfassung zur richtigen Uhrzeit kommt.',
		'look.timezoneDevice': 'Dieses Gerät steht auf der Zeit von {zone}.',
		'look.timezoneFix': 'Übernehmen',
		'look.timezoneSearch': 'Stadt suchen',
		'look.timezoneNone':
			'Diese Stadt gibt es hier nicht. Versuch es mit einer größeren in der Nähe.',

		'notify.title': 'Benachrichtigungen',
		'notify.hint':
			'In BeeProject siehst du unter der Glocke immer alles. Hier wählst du, was zusätzlich auf deine Geräte oder per E-Mail kommt.',
		'notify.default':
			'Du musst nichts ändern: Neues kommt gebündelt per E-Mail, und nur, was du hier noch nicht gelesen hast.',
		'mail.unavailable':
			'Dieser Server kann noch keine E-Mails verschicken. Sobald das eingerichtet ist, gilt, was hier gewählt ist.',
		'mail.noAddress':
			'Deine Anmeldung hat uns keine E-Mail-Adresse mitgegeben, deshalb können wir dir nichts schicken.',
		'mail.enabled': 'E-Mails an mich schicken',
		'mail.to': 'An {email}',
		'mail.off': 'Gar keine E-Mails, auch keine Zusammenfassung.',
		'mail.test': 'Testmail senden',
		'mail.testSent':
			'Unterwegs an {email}. In ein paar Minuten noch nicht da? Dann schau in den Spam-Ordner.',
		'mail.testFailed': 'Das hat nicht geklappt.',
		'mail.testServer':
			'Der Mailserver ist nicht erreichbar oder hat die Nachricht nicht angenommen. Sag Bescheid, wer BeeProject betreibt.',
		'mail.testSoon': 'Gerade ging schon eine raus. Versuch es in ein paar Sekunden nochmal.',

		'delay.title': 'Mails sammeln für',
		'delay.0': 'Sofort senden',
		'delay.minutes': '{count} Minuten',
		'delay.hours': { one: '{count} Stunde', other: '{count} Stunden' },
		'delay.hint0':
			'Jede Benachrichtigung kommt, sobald etwas passiert. Das können viele Mails sein.',
		'delay.hint':
			'Was innerhalb von {time} passiert, kommt als eine Mail. Was du bis dahin hier gelesen hast, bleibt weg.',

		'kinds.title': 'Schick mir eine Mail, wenn',
		'kind.assigned': 'mir jemand eine Aufgabe gibt',
		'kind.mentioned': 'mich jemand erwähnt',
		'kind.commented': 'jemand eine meiner Aufgaben kommentiert',
		'kind.unblocked': 'eine meiner Aufgaben nicht mehr blockiert ist',
		'kind.changed': 'sich eine Aufgabe ändert, die ich beobachte',
		'kind.changedHint':
			'Du beobachtest, was du anlegst, bekommst, kommentierst oder worin du erwähnt wirst, und was du selbst mit „Beobachten“ auswählst.',

		'digest.title': 'Zusammenfassung per E-Mail',
		'digest.hint': 'Wenn du magst: eine Mail mit dem, was für dich ansteht.',
		'digest.how': 'Wie oft',
		'digest.off': 'Nie',
		'digest.daily': 'Täglich',
		'digest.weekly': 'Wöchentlich',
		'digest.weekday': 'Tag',
		'digest.time': 'Uhrzeit',
		'digest.clock': '{time} Uhr',
		'digest.everyDay': 'Jeden Tag um {time}, das nächste Mal {when}',
		'digest.everyWeek': 'Jeden {weekday} um {time}, das nächste Mal {when}',
		'digest.today': 'heute.',
		'digest.tomorrow': 'morgen.',
		'digest.on': 'am {date}',
		'digest.contains': 'Das steht drin',
		'digest.next': 'Was für dich als Nächstes dran ist, aus allen Projekten',
		'digest.due': 'Was bald fällig oder überfällig ist',
		'digest.waiting': 'Worauf du wartest',
		'digest.open': 'Was zu kaufen und zu entscheiden ist',
		'digest.news': 'Was sich bei beobachteten Aufgaben getan hat',
		'digest.empty': 'Gibt es nichts zu berichten, kommt keine Mail.',
		'preview.open': 'Vorschau ansehen',
		'preview.title': 'Deine Zusammenfassung, käme sie jetzt',
		'preview.empty': 'Gerade gibt es nichts zu berichten, es käme also keine Mail.',

		'projects.title': 'Ganze Projekte beobachten',
		'projects.hint':
			'Du bekommst Bescheid, sobald sich an irgendeiner Aufgabe dieser Projekte etwas tut. Sonst hörst du nur von den Aufgaben, die du beobachtest.',
		'projects.none': 'Du hast noch keine Projekte.',

		'sessions.title': 'Anmeldung',
		'sessions.here': 'Dieses Gerät',
		'sessions.hereHint': 'Du bleibst 30 Tage angemeldet.',
		'sessions.all': 'Alle Geräte',
		'sessions.allHint':
			'Falls ein Handy verloren ging oder du irgendwo das Abmelden vergessen hast.'
	}
});
