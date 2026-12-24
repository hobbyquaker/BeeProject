/**
 * Stand-ins for SvelteKit's `$app/*` modules in component tests:
 *
 *   vi.mock('$app/state', async () => (await import('../test/app-mocks')).state);
 *   vi.mock('$app/navigation', async () => (await import('../test/app-mocks')).navigation);
 *   setUrl('/p/BAD/board?task=BAD-1');
 */
import { vi } from 'vitest';

const pageState = {
	url: new URL('http://localhost/'),
	params: {} as Record<string, string>,
	route: { id: '/' as string | null },
	status: 200,
	error: null as { message: string } | null
};

export function setUrl(path: string, params: Record<string, string> = {}, routeId = path) {
	pageState.url = new URL(path, 'http://localhost');
	pageState.params = params;
	pageState.route = { id: routeId };
}

export const goto = vi.fn(async (to: string) => {
	pageState.url = new URL(to, 'http://localhost');
});

export const state = { page: pageState };
export const navigation = {
	goto,
	invalidateAll: vi.fn(),
	afterNavigate: vi.fn(),
	beforeNavigate: vi.fn()
};
