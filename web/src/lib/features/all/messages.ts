import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		'filter.label': 'Show projects',
		'filter.show': 'Show {name}',
		'filter.all': 'Show all',
		'none.title': 'No project chosen',
		'none.body': 'Switch on at least one project above.',
		'empty.title': 'No projects yet',
		'empty.body': 'Here you will see what is open in all your projects.',
		'empty.toProjects': 'To the projects'
	},
	de: {
		'filter.label': 'Projekte anzeigen',
		'filter.show': '{name} anzeigen',
		'filter.all': 'Alle anzeigen',
		'none.title': 'Kein Projekt ausgewählt',
		'none.body': 'Schalte oben mindestens ein Projekt ein.',
		'empty.title': 'Noch keine Projekte',
		'empty.body': 'Hier siehst du, was in all deinen Projekten offen ist.',
		'empty.toProjects': 'Zu den Projekten'
	}
});
