import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		bell: {
			zero: 'Notifications',
			one: 'Notifications, {count} unread',
			other: 'Notifications, {count} unread'
		},
		readAll: 'Mark all as read',
		read: 'Mark as read',
		unread: 'unread',
		someone: 'Someone',
		assigned: '{name} gave you a task',
		commented: { one: '{name} wrote a comment', other: '{name} wrote {count} comments' },
		mentioned: '{name} mentioned you',
		unblocked: '{name} cleared the way, you can start',
		changed: '{name} changed something',
		earlier: { one: '{count} earlier change', other: '{count} earlier changes' },
		show: 'Open',
		more: { one: '{count} new notification', other: '{count} new notifications' },
		showAll: 'Show',
		older: 'Older ones are not shown.'
	},
	de: {
		bell: {
			zero: 'Benachrichtigungen',
			one: 'Benachrichtigungen, {count} ungelesen',
			other: 'Benachrichtigungen, {count} ungelesen'
		},
		readAll: 'Alle gelesen',
		read: 'Als gelesen markieren',
		unread: 'ungelesen',
		someone: 'Jemand',
		assigned: '{name} hat dir eine Aufgabe gegeben',
		commented: {
			one: '{name} hat kommentiert',
			other: '{name} hat {count} Kommentare geschrieben'
		},
		mentioned: '{name} hat dich erwähnt',
		unblocked: '{name} hat den Weg frei gemacht, du kannst loslegen',
		changed: '{name} hat etwas geändert',
		earlier: { one: '{count} frühere Änderung', other: '{count} frühere Änderungen' },
		show: 'Öffnen',
		more: { one: '{count} neue Benachrichtigung', other: '{count} neue Benachrichtigungen' },
		showAll: 'Zeigen',
		older: 'Ältere werden nicht gezeigt.'
	}
});
