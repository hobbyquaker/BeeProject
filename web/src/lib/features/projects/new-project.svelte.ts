/** Opens the "new project" dialog, optionally with a suggestion to start from. */
import { ui } from '$lib/stores/ui.svelte';

let suggestedName = $state('');

export const newProject = {
	/** Filled into the name field, selected, so typing replaces it. */
	get suggestedName(): string {
		return suggestedName;
	},
	open(name = '') {
		suggestedName = name;
		ui.newProjectOpen = true;
	},
	/** The dialog calls this when it closes, so the next plain opening starts empty. */
	clear() {
		suggestedName = '';
	}
};
