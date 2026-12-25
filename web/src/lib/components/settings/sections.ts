/**
 * The section of a settings page that an address names: `/settings#notifications`. Older links to the
 * project settings say `?section=columns`; `moved` leads names that are gone to where their content is.
 */
export function sectionOf<T extends string>(
	url: { hash: string; searchParams: Pick<URLSearchParams, 'get'> },
	ids: readonly T[],
	moved: Readonly<Record<string, T>> = {}
): T {
	for (const name of [url.hash.slice(1), url.searchParams.get('section') ?? '']) {
		if (ids.includes(name as T)) return name as T;
		if (Object.hasOwn(moved, name) && ids.includes(moved[name])) return moved[name];
	}
	return ids[0];
}
