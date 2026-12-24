import { defineMessages } from '$lib/i18n/index.svelte';

export const t = defineMessages({
	en: {
		/** The entry in the account menu (and on the phone's "More" screen). */
		menu: 'Profile picture',
		title: 'Profile picture',
		description: 'This is how the others see you on tasks and comments.',
		'source.none': 'You have no picture yet, so the others see your initials.',
		'source.signIn': 'This picture comes from your sign-in. You can pick another one here.',
		'source.uploaded': 'You picked this picture yourself.',
		choose: 'Choose a picture',
		chooseOther: 'Choose another picture',
		dropHint: 'or drag a picture here',
		pasteHint: 'You can also paste one from the clipboard.',
		dropNow: 'Drop the picture here',
		remove: 'Remove picture',
		removed: 'Your picture has been removed.',
		saved: 'Your new picture is set.',
		save: 'Save',
		back: 'Other picture',
		opening: 'Opening the picture …',
		unreadable: 'This file cannot be opened as a picture. A photo as JPG or PNG works best.',
		notAPicture: 'That is not a picture. Please choose a photo.',
		'crop.label': 'Detail of the picture',
		'crop.help':
			'Drag the picture to move it. Arrow keys move it too, plus and minus change the size.',
		'crop.hint': 'Drag to move',
		zoom: 'Size',
		zoomIn: 'Larger',
		zoomOut: 'Smaller',
		preview: 'Preview',
		'preview.comment': 'Looks good!'
	},
	de: {
		menu: 'Profilbild',
		title: 'Profilbild',
		description: 'So sehen dich die anderen bei Aufgaben und Kommentaren.',
		'source.none': 'Du hast noch kein Bild, die anderen sehen deine Initialen.',
		'source.signIn': 'Dieses Bild kommt von deiner Anmeldung. Hier kannst du ein anderes wählen.',
		'source.uploaded': 'Dieses Bild hast du selbst ausgesucht.',
		choose: 'Bild auswählen',
		chooseOther: 'Anderes Bild auswählen',
		dropHint: 'oder ein Bild hierher ziehen',
		pasteHint: 'Du kannst auch eines aus der Zwischenablage einfügen.',
		dropNow: 'Bild hier loslassen',
		remove: 'Bild entfernen',
		removed: 'Dein Bild wurde entfernt.',
		saved: 'Dein neues Bild ist gesetzt.',
		save: 'Speichern',
		back: 'Anderes Bild',
		opening: 'Bild wird geöffnet …',
		unreadable:
			'Diese Datei lässt sich nicht als Bild öffnen. Am besten klappt ein Foto als JPG oder PNG.',
		notAPicture: 'Das ist kein Bild. Bitte wähle ein Foto aus.',
		'crop.label': 'Bildausschnitt',
		'crop.help':
			'Zieh das Bild, um es zu verschieben. Die Pfeiltasten verschieben es auch, Plus und Minus ändern die Größe.',
		'crop.hint': 'Ziehen zum Verschieben',
		zoom: 'Größe',
		zoomIn: 'Größer',
		zoomOut: 'Kleiner',
		preview: 'Vorschau',
		'preview.comment': 'Sieht gut aus!'
	}
});
