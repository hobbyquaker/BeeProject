/** Shell state that several places need to open or close. */
const COLLAPSED_KEY = 'bee.sidebar';

function readCollapsed(): boolean {
	try {
		return localStorage.getItem(COLLAPSED_KEY) === 'collapsed';
	} catch {
		return false;
	}
}

let sidebarCollapsed = $state(typeof localStorage !== 'undefined' ? readCollapsed() : false);
let mobileNavOpen = $state(false);
let paletteOpen = $state(false);
let newProjectOpen = $state(false);
let sidePanel = $state<number | null>(null);

export const ui = {
	/** The desktop sidebar is reduced to its icon rail. Persisted. */
	get sidebarCollapsed(): boolean {
		return sidebarCollapsed;
	},
	set sidebarCollapsed(v: boolean) {
		sidebarCollapsed = v;
		try {
			localStorage.setItem(COLLAPSED_KEY, v ? 'collapsed' : 'open');
		} catch {
			// not persisted
		}
	},
	/** The off-canvas navigation on narrow screens. */
	get mobileNavOpen(): boolean {
		return mobileNavOpen;
	},
	set mobileNavOpen(v: boolean) {
		mobileNavOpen = v;
	},
	/** The command palette (task 15 renders it; the top bar's search field opens it). */
	get paletteOpen(): boolean {
		return paletteOpen;
	},
	set paletteOpen(v: boolean) {
		paletteOpen = v;
	},
	/** The "new project" dialog (task 10 renders it; the sidebar opens it). */
	get newProjectOpen(): boolean {
		return newProjectOpen;
	},
	set newProjectOpen(v: boolean) {
		newProjectOpen = v;
	},
	/**
	 * The width in pixels a panel beside the page takes (the assistant); 0 while it covers the page, null
	 * without one. What is laid over the page from the right (Drawer) keeps clear of it.
	 */
	get sidePanel(): number | null {
		return sidePanel;
	},
	set sidePanel(v: number | null) {
		sidePanel = v;
	}
};
