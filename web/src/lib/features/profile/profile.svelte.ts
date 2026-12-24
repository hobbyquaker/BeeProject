/**
 * The profile picture dialog (item 40, D-25). `ProfileDialog` is mounted once by the app
 * layout, also on the phone routes; open it from anywhere:
 *
 *   import { profile } from '$lib/features/profile';
 *   profile.open();
 */
let open = $state(false);

export const profile = {
	get isOpen(): boolean {
		return open;
	},
	set isOpen(v: boolean) {
		open = v;
	},
	open(): void {
		open = true;
	},
	close(): void {
		open = false;
	}
};
