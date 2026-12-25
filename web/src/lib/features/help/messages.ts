import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		title: 'Help',
		missing: 'There is no such page in the guide.',
		error: 'The guide could not be loaded.',
		start: 'To the start of the guide'
	},
	de: {
		title: 'Hilfe',
		missing: 'Diese Seite gibt es in der Hilfe nicht.',
		error: 'Die Hilfe konnte nicht geladen werden.',
		start: 'Zum Anfang der Hilfe'
	}
});
