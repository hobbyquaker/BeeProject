import { SvelteMap } from 'svelte/reactivity';
import type { Id } from '$lib/api';

/** The column each project's board shows, so coming back to the tab finds it again. */
export const columnOnScreen = new SvelteMap<Id, Id>();
