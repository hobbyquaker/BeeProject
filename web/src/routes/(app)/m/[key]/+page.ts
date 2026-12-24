import { redirect } from '@sveltejs/kit';
import { phone } from '$lib/features/mobile/phone.svelte';
import type { PageLoad } from './$types';

/** `/m/KEY` is the view one was in the last time, at first the list of tasks. */
export const load: PageLoad = ({ params, url }) => {
	redirect(307, `/m/${params.key}/${phone.lastView(params.key)}${url.search}`);
};
