// See https://svelte.dev/docs/kit/types#app.d.ts
// for information about these interfaces
declare global {
	namespace App {
		// interface Error {}
		// interface Locals {}
		// interface PageData {}
		interface PageState {
			/**
			 * On a phone the assistant is an area of its own, laid over the page one came from: opened by
			 * its tab, by a button on the page, or because the app was left there.
			 */
			assistant?: 'tab' | 'button' | 'start';
		}
		// interface Platform {}
	}
}

export {};
