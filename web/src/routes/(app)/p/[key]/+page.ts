import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/** `/p/KEY` is the board. */
export const load: PageLoad = ({ params, url }) => {
	redirect(307, `/p/${params.key}/board${url.search}`);
};
