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
}

interface Pending extends ConfirmOptions {
	resolve: (ok: boolean) => void;
}

let current = $state<Pending | null>(null);

export const confirmState = {
	get current(): Pending | null {
		return current;
	},
	answer(ok: boolean) {
		current?.resolve(ok);
		current = null;
	}
};

export function confirm(options: ConfirmOptions): Promise<boolean> {
	current?.resolve(false);
	return new Promise((resolve) => {
		current = { ...options, resolve };
	});
}
