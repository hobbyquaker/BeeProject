/** Whether the server can be reached, for the lines that say so. A short hiccup is not worth a word. */
import { live } from './live.svelte';
import { session } from './session.svelte';

const PATIENCE = 2500;
let offline = $state(false);
let lost = $state(false);

export const connection = {
	get down(): boolean {
		return offline || lost || session.restored;
	},
	/** For the app layout: called once while it is set up. */
	watch() {
		$effect(() => {
			offline = !navigator.onLine;
			const off = () => (offline = true);
			const on = () => {
				offline = false;
				live.wake();
			};
			window.addEventListener('offline', off);
			window.addEventListener('online', on);
			return () => {
				window.removeEventListener('offline', off);
				window.removeEventListener('online', on);
			};
		});
		$effect(() => {
			if (live.status !== 'reconnecting' && live.status !== 'connecting') {
				lost = false;
				return;
			}
			const timer = setTimeout(() => (lost = true), PATIENCE);
			return () => clearTimeout(timer);
		});
	}
};
