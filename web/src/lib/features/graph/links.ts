/** The address of a project's graph, all of it or one task's subtasks (`?focus=EG2-1`). */
import { projectHref } from '$lib/components/shell';

/** Also under the phone layout: the app layout turns the address into the phone's. */
export function graphHref(ref: string): string {
	const key = ref.slice(0, ref.lastIndexOf('-'));
	return `${projectHref(key, 'graph')}?focus=${encodeURIComponent(ref)}`;
}
