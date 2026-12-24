/** The currency the prices of options are shown in: the open project's, unless a host says otherwise. */
import { getContext, setContext } from 'svelte';
import { currentProject } from '$lib/stores/projects.svelte';

const KEY = Symbol('decisions.currency');

/** For a host outside a project page (`<TaskDecisions currency>`). */
export function provideCurrency(get: () => string | undefined): void {
	setContext(KEY, get);
}

/** A getter, so it stays reactive: `const currency = useCurrency(); … currency()`. */
export function useCurrency(): () => string {
	const given = getContext<(() => string | undefined) | undefined>(KEY);
	return () => given?.() ?? currentProject.currency;
}
