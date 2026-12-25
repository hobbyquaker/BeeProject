import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		on: 'Notify me on this device',
		'on.hint': 'At once, with the task’s name, on the lock screen too.',
		test: 'Send a test',
		'test.sent': 'Sent. It should show up any moment.',
		'test.soon': 'One was sent a moment ago. Try again in a few seconds.',
		'test.gone': 'This device had been switched off meanwhile. Switch it on again.',
		'test.failed': 'That did not work. Try again later, or tell whoever runs BeeProject.',
		'cannot.home-screen':
			'On an iPhone or iPad this works in the app only: tap the share button, then “Add to Home Screen”, and open BeeProject from there.',
		'cannot.insecure': 'Notifications need a secure address (https). Tell whoever runs BeeProject.',
		'cannot.unsupported': 'This browser cannot show notifications.',
		'cannot.unsupportedApple': 'This needs iOS 16.4 or newer.',
		blocked:
			'Notifications from BeeProject are blocked here. Allow them in the settings of your browser, then come back.',
		blockedApple:
			'Notifications from BeeProject are switched off here. Allow them in the iPhone’s or iPad’s Settings under “Notifications”, then come back.',
		dismissed:
			'Without your permission nothing can be shown. Switch it on again to be asked again.',
		failed: 'That did not work. Check your connection and try again.',
		others: 'Your other devices',
		seen: 'Last opened {when}',
		remove: 'No more notifications on {name}',
		kinds: 'Notify me when'
	},
	de: {
		on: 'Auf diesem Gerät benachrichtigen',
		'on.hint': 'Sofort, mit dem Namen der Aufgabe, auch auf dem Sperrbildschirm.',
		test: 'Test senden',
		'test.sent': 'Verschickt. Die Nachricht müsste gleich auftauchen.',
		'test.soon': 'Gerade ging schon eine raus. Versuch es in ein paar Sekunden nochmal.',
		'test.gone': 'Dieses Gerät war inzwischen abgemeldet. Schalte es noch einmal ein.',
		'test.failed':
			'Das hat nicht geklappt. Versuch es später nochmal oder sag Bescheid, wer BeeProject betreibt.',
		'cannot.home-screen':
			'Auf iPhone und iPad geht das nur in der App: Tippe auf „Teilen“, dann auf „Zum Home-Bildschirm“, und öffne BeeProject von dort.',
		'cannot.insecure':
			'Benachrichtigungen brauchen eine sichere Adresse (https). Sag Bescheid, wer BeeProject betreibt.',
		'cannot.unsupported': 'Dieser Browser kann keine Benachrichtigungen anzeigen.',
		'cannot.unsupportedApple': 'Dafür ist iOS 16.4 oder neuer nötig.',
		blocked:
			'Benachrichtigungen von BeeProject sind hier blockiert. Erlaube sie in den Einstellungen deines Browsers und komm dann zurück.',
		blockedApple:
			'Benachrichtigungen von BeeProject sind hier ausgeschaltet. Erlaube sie in den Einstellungen von iPhone oder iPad unter „Mitteilungen“ und komm dann zurück.',
		dismissed:
			'Ohne deine Erlaubnis kann nichts angezeigt werden. Schalte es noch einmal ein, dann wirst du wieder gefragt.',
		failed: 'Das hat nicht geklappt. Prüf deine Verbindung und versuch es nochmal.',
		others: 'Deine anderen Geräte',
		seen: 'Zuletzt geöffnet {when}',
		remove: 'Keine Benachrichtigungen mehr auf {name}',
		kinds: 'Benachrichtige mich, wenn'
	}
});
