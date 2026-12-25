import { redirect } from '@sveltejs/kit';
import { ALL } from '$lib/components/shell/nav';
import { phone } from '$lib/features/mobile/phone.svelte';
import type { PageLoad } from './$types';

/** `/m/all` is the view one was in the last time, at first the list of tasks. */
export const load: PageLoad = ({ url }) => {
	redirect(307, `/m/all/${phone.lastView(ALL)}${url.search}`);
};
