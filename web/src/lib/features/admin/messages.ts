import { defineMessages } from '$lib/i18n/index.svelte';

/** The administration (`/admin`). The words of the assistant's section are in `settings/assistant-messages`. */
export const t = defineMessages({
	en: {
		title: 'Administration',
		scope: 'For everybody who uses this BeeProject. Only admins get here.',
		menuHint: 'Assistant, e-mail, this installation',
		'denied.title': 'This is for admins',
		'denied.text':
			'What applies to everybody is set here. Your own settings are in a place of their own.',
		'denied.action': 'To your settings',

		'mail.title': 'E-mail',
		'mail.hint': 'Whether BeeProject can send notifications and summaries.',
		'mail.state': 'Sending',
		'mail.on': 'Set up',
		'mail.off': 'Not set up',
		'mail.offText':
			'So nobody gets e-mail; everything still shows under the bell. The mail server is set where BeeProject is installed (BEE_SMTP_HOST and the lines after it in the configuration).',
		'mail.server': 'Mail server',
		'mail.from': 'Sender',
		'mail.last': 'Last sent',
		'mail.lastHint': 'Test e-mails do not count',
		'mail.never': 'Nothing yet',
		'mail.waiting': 'Waiting to be sent',
		'mail.failed': 'Could not be sent',
		'mail.failedHint': 'Given up after several attempts.',
		'mail.error': 'The mail server’s answer',
		'mail.who': 'Everybody chooses for themselves what comes by e-mail.',
		'mail.mine': 'Your own choice',

		'instance.title': 'This installation',
		'instance.hint': 'To look at only: it is set where BeeProject is installed.',
		'instance.version': 'Version',
		'instance.address': 'Address',
		'instance.signIn': 'Sign-in',
		'instance.signInNone': 'Without a password',
		'instance.devAuth':
			'Anybody can sign in as anybody (BEE_DEV_AUTH). That is meant for trying things out only.',
		'instance.admins': 'Admins',
		'instance.adminsHint': 'BEE_ADMINS in the configuration',
		'instance.people': 'People',
		'instance.projects': 'Projects',
		'instance.projectsHint': 'Everybody’s, archived ones included',
		'instance.upload': 'Largest file',
		'instance.uploadValue': '{count} MB',
		'instance.defaults': 'Language and time zone',
		'instance.defaultsHint': 'For people who have not chosen theirs',
		'instance.mirror': 'Copy of the wiki in a git repository',
		'instance.yes': 'Yes',
		'instance.no': 'No'
	},
	de: {
		title: 'Verwaltung',
		scope: 'Für alle, die dieses BeeProject benutzen. Hierher kommen nur Admins.',
		menuHint: 'Assistent, E-Mail, diese Installation',
		'denied.title': 'Das ist nur für Admins',
		'denied.text':
			'Hier wird eingestellt, was für alle gilt. Deine eigenen Einstellungen stehen woanders.',
		'denied.action': 'Zu deinen Einstellungen',

		'mail.title': 'E-Mail',
		'mail.hint': 'Ob BeeProject Benachrichtigungen und Zusammenfassungen verschicken kann.',
		'mail.state': 'Versand',
		'mail.on': 'Eingerichtet',
		'mail.off': 'Nicht eingerichtet',
		'mail.offText':
			'Deshalb bekommt niemand E-Mails; unter der Glocke steht trotzdem alles. Den Mailserver trägt man dort ein, wo BeeProject installiert ist (BEE_SMTP_HOST und die Zeilen danach in der Konfiguration).',
		'mail.server': 'Mailserver',
		'mail.from': 'Absender',
		'mail.last': 'Zuletzt verschickt',
		'mail.lastHint': 'Testmails zählen nicht',
		'mail.never': 'Noch nichts',
		'mail.waiting': 'Wartet auf den Versand',
		'mail.failed': 'Ging nicht raus',
		'mail.failedHint': 'Nach mehreren Versuchen aufgegeben.',
		'mail.error': 'Antwort des Mailservers',
		'mail.who': 'Was per E-Mail kommt, wählt jeder für sich.',
		'mail.mine': 'Deine Auswahl',

		'instance.title': 'Diese Installation',
		'instance.hint': 'Nur zum Ansehen: Eingestellt wird das dort, wo BeeProject installiert ist.',
		'instance.version': 'Version',
		'instance.address': 'Adresse',
		'instance.signIn': 'Anmeldung',
		'instance.signInNone': 'Ohne Passwort',
		'instance.devAuth':
			'Jeder kann sich als jeder anmelden (BEE_DEV_AUTH). Das ist nur zum Ausprobieren gedacht.',
		'instance.admins': 'Admins',
		'instance.adminsHint': 'BEE_ADMINS in der Konfiguration',
		'instance.people': 'Personen',
		'instance.projects': 'Projekte',
		'instance.projectsHint': 'Von allen, auch archivierte',
		'instance.upload': 'Größte Datei',
		'instance.uploadValue': '{count} MB',
		'instance.defaults': 'Sprache und Zeitzone',
		'instance.defaultsHint': 'Für alle, die nichts gewählt haben',
		'instance.mirror': 'Kopie des Wikis in einem Git-Repository',
		'instance.yes': 'Ja',
		'instance.no': 'Nein'
	}
});
