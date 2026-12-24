// A single page app: everything renders in the browser, the Go binary serves index.html.
export const ssr = false;
export const prerender = false;

export async function load() {
	// `npm run dev:mock`: an in-browser stand-in for the backend, never part of a build.
	if (import.meta.env.DEV && import.meta.env.VITE_MOCK === '1') {
		const { installMock } = await import('$lib/dev/mock');
		installMock();
	}
	return {};
}
