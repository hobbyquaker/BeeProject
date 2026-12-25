import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';

/** `/all` is the board, like `/p/KEY`. */
export const load: PageLoad = ({ url }) => {
	redirect(307, `/all/board${url.search}`);
};
