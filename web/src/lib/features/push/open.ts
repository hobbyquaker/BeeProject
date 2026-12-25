/** A tapped notification opens its task in the window that is there (see service-worker/push.ts). */
import { goto } from '$app/navigation';

export function followNotifications(): () => void {
	const worker = navigator.serviceWorker;
	if (!worker) return () => {};
	const go = (e: MessageEvent) => {
		const { type, path } = (e.data ?? {}) as { type?: unknown; path?: unknown };
		// Only a path of this app: "//example.org" would be another one.
		if (type === 'bee.open' && typeof path === 'string' && /^\/(?![/\\])/.test(path))
			void goto(path);
	};
	worker.addEventListener('message', go);
	return () => worker.removeEventListener('message', go);
}
