/**
 * Toasts: short feedback at the edge of the screen.
 *
 *   toast.success('Saved');
 *   toast.error(err);                       // an ApiError becomes a readable message
 *   toast.info('Task done', { action: { label: 'Undo', run: undo } });
 */
import { errorMessage } from '$lib/utils/errors';

export type ToastKind = 'info' | 'success' | 'error';

export interface ToastOptions {
	/** A second, quieter line. */
	description?: string;
	/** Milliseconds; 0 keeps it until dismissed. Default 4000 (errors 7000). */
	duration?: number;
	action?: { label: string; run: () => void };
}

export interface Toast extends ToastOptions {
	id: number;
	kind: ToastKind;
	message: string;
}

let next = 1;
const items = $state<Toast[]>([]);
const timers = new Map<number, ReturnType<typeof setTimeout>>();

function push(kind: ToastKind, message: string, opts: ToastOptions = {}): number {
	const id = next++;
	items.push({ id, kind, message, ...opts });
	if (items.length > 4) dismiss(items[0].id);
	schedule(id, opts.duration ?? (kind === 'error' ? 7000 : 4000));
	return id;
}

function schedule(id: number, duration: number) {
	clearTimeout(timers.get(id));
	timers.delete(id);
	if (duration > 0)
		timers.set(
			id,
			setTimeout(() => dismiss(id), duration)
		);
}

/** Change a toast in place and start its time again; false when it is gone already. */
function update(id: number, message: string, opts: ToastOptions = {}): boolean {
	const i = items.findIndex((t) => t.id === id);
	if (i < 0) return false;
	items[i] = { id, kind: items[i].kind, message, ...opts };
	schedule(id, opts.duration ?? 4000);
	return true;
}

function dismiss(id: number) {
	const i = items.findIndex((t) => t.id === id);
	if (i >= 0) items.splice(i, 1);
	const timer = timers.get(id);
	if (timer) clearTimeout(timer);
	timers.delete(id);
}

export const toast = {
	get items(): readonly Toast[] {
		return items;
	},
	info: (message: string, opts?: ToastOptions) => push('info', message, opts),
	success: (message: string, opts?: ToastOptions) => push('success', message, opts),
	/** Takes a message or any thrown value (an `ApiError` is translated). */
	error: (error: unknown, opts?: ToastOptions) =>
		push('error', typeof error === 'string' ? error : errorMessage(error), opts),
	update,
	dismiss,
	clear() {
		for (const t of [...items]) dismiss(t.id);
	}
};
