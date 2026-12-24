/** Light and dark theme: follows the system by default, the choice is persisted. */
export type ThemePreference = 'system' | 'light' | 'dark';
export type Theme = 'light' | 'dark';

const STORAGE_KEY = 'bee.theme';
/** `--canvas` of each theme as hex (app.css); also in app.html, before the first paint. */
const BAR_COLORS: Record<Theme, string> = { light: '#fbfaf8', dark: '#131210' };

function read(): ThemePreference {
	try {
		const v = localStorage.getItem(STORAGE_KEY);
		if (v === 'light' || v === 'dark') return v;
	} catch {
		// storage blocked
	}
	return 'system';
}

const mq =
	typeof window !== 'undefined' && typeof window.matchMedia === 'function'
		? window.matchMedia('(prefers-color-scheme: dark)')
		: null;

let preference = $state<ThemePreference>(typeof localStorage !== 'undefined' ? read() : 'system');
let systemDark = $state(mq?.matches ?? false);
mq?.addEventListener('change', (e) => {
	systemDark = e.matches;
	apply();
});

function resolved(): Theme {
	return preference === 'system' ? (systemDark ? 'dark' : 'light') : preference;
}

function apply() {
	if (typeof document === 'undefined') return;
	const el = document.documentElement;
	// No transitions while the colours flip, or everything fades at a different speed.
	el.classList.add('theme-switching');
	el.dataset.theme = resolved();
	// The browser's and the installed app's bars take the page's colour, not the system's.
	for (const m of document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]'))
		m.content = BAR_COLORS[resolved()];
	requestAnimationFrame(() => requestAnimationFrame(() => el.classList.remove('theme-switching')));
}

export const theme = {
	get preference(): ThemePreference {
		return preference;
	},
	/** What is shown right now. */
	get current(): Theme {
		return resolved();
	},
	set(next: ThemePreference) {
		preference = next;
		try {
			if (next === 'system') localStorage.removeItem(STORAGE_KEY);
			else localStorage.setItem(STORAGE_KEY, next);
		} catch {
			// not persisted
		}
		apply();
	},
	toggle() {
		theme.set(resolved() === 'dark' ? 'light' : 'dark');
	}
};
