import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		title: 'Licences',
		intro:
			'BeeProject is free software under the GNU Affero General Public License 3.0. It is built with the work of many others; what they ask to be passed on is here.',
		plain: 'As plain text',
		error: 'The licences could not be loaded.'
	},
	de: {
		title: 'Lizenzen',
		intro:
			'BeeProject ist freie Software unter der GNU Affero General Public License 3.0. Darin steckt die Arbeit vieler anderer; was sie weitergegeben haben möchten, steht hier (auf Englisch, im Wortlaut).',
		plain: 'Als reiner Text',
		error: 'Die Lizenzen konnten nicht geladen werden.'
	}
});
