/**
 * Ask before something that cannot be undone:
 *
 *   if (await confirm({ title: 'Delete this task?', body: 'Its subtasks go with it.', danger: true, confirmLabel: 'Delete' })) …
 *
 * Rendered by <ConfirmHost /> in the root layout.
 */
export interface ConfirmOptions {
	title: string;
	body?: string;
	confirmLabel?: string;
	cancelLabel?: string;
	/** A red confirm button. */
	danger?: boolean;
	/** A box to tick, unticked at first, for something else that can go with it: see `confirmWith`. */
	option?: string;
}

interface Pending extends ConfirmOptions {
	resolve: (ok: boolean, ticked: boolean) => void;
}

let current = $state<Pending | null>(null);

export const confirmState = {
	get current(): Pending | null {
		return current;
	},
	answer(ok: boolean, ticked = false) {
		current?.resolve(ok, ticked);
		current = null;
	}
};

export async function confirm(options: Omit<ConfirmOptions, 'option'>): Promise<boolean> {
	return (await confirmWith(options)).ok;
}

/**
 * The same with a box to tick (`option`). The tick counts with either button; whoever closes the
 * dialog without one has ticked nothing.
 */
export function confirmWith(options: ConfirmOptions): Promise<{ ok: boolean; ticked: boolean }> {
	current?.resolve(false, false);
	return new Promise((resolve) => {
		current = { ...options, resolve: (ok, ticked) => resolve({ ok, ticked }) };
	});
}
