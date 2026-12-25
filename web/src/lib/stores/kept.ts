/**
 * What this device keeps for a time without a connection (item 102): who is signed in, the
 * projects, the shopping lists that were opened, and the ticks that still have to be sent.
 *
 * In localStorage and not in IndexedDB: it is little, a tick must be written before iOS can put the app
 * to sleep, and Safari clears both by the same rules. The service worker keeps the app itself and
 * never any data.
 *
 * Only one person's data is here at a time: another one who signs in finds nothing, signing out
 * removes everything, and when a session ends by itself only the unsent ticks stay for its owner.
 */
import type { Id, Project, ProjectDetail, ShoppingGroup, User } from '$lib/api';

const ALL = 'bee.kept.';
/** Count up when the shape of the API's answers changes so that an old copy would break a view. */
const PREFIX = ALL + '1.';
const OWNER = PREFIX + 'owner';
const USER = PREFIX + 'user';
const PROJECTS = PREFIX + 'projects';
const PROJECT = PREFIX + 'project.';
const SHOPPING = PREFIX + 'shopping.';

/** How long the server may take before the copy is shown meanwhile. */
const PATIENCE = 3000;

interface KeptShopping {
	at: number;
	groups: ShoppingGroup[];
}

function read<T>(key: string): T | null {
	try {
		return JSON.parse(localStorage.getItem(key) ?? 'null') as T | null;
	} catch {
		return null; // storage blocked, or not readable
	}
}

function keys(): string[] {
	try {
		return Object.keys(localStorage).filter((k) => k.startsWith(ALL));
	} catch {
		return [];
	}
}

function remove(which: (key: string) => boolean) {
	for (const k of keys()) if (which(k)) localStorage.removeItem(k);
}

/** Writes; `false` when it did not work. Without room the lists of the other projects give way. */
function write(key: string, value: unknown): boolean {
	const text = JSON.stringify(value);
	try {
		localStorage.setItem(key, text);
		return true;
	} catch {
		try {
			remove((k) => k.startsWith(SHOPPING) && k !== key);
			localStorage.setItem(key, text);
			return true;
		} catch {
			return false;
		}
	}
}

/** Whose copies this tab writes. After signing out in another tab a late answer must not be kept. */
let owner: Id | null = null;
function mine(): boolean {
	const now = read<Id>(OWNER);
	// Started without a connection: nobody has signed in here, but somebody was.
	owner ??= now;
	return now !== null && now === owner;
}

const wiped = new Set<() => void>();

export const kept = {
	/** The app started from the copies: do not wait for a server that did not answer just now. */
	away: false,

	user: () => read<User>(USER),
	/** Somebody has signed in, or still is. The copies of anybody else go. */
	keepUser(user: User) {
		if (read(OWNER) !== user.id) kept.wipe();
		owner = user.id;
		write(OWNER, user.id);
		write(USER, user);
	},

	projects: () => read<Project[]>(PROJECTS),
	/** The active projects. What was kept of others goes. */
	keepProjects(list: readonly Project[]) {
		if (!mine()) return;
		write(PROJECTS, list);
		const gone = (k: string, prefix: string) =>
			k.startsWith(prefix) && !list.some((p) => k === prefix + p.id);
		remove((k) => gone(k, PROJECT) || gone(k, SHOPPING));
	},
	project(key: string): ProjectDetail | null {
		const id = kept.projects()?.find((p) => p.key === key)?.id;
		return id === undefined ? null : read<ProjectDetail>(PROJECT + id);
	},
	keepProject(p: ProjectDetail) {
		if (mine() && !p.archived) write(PROJECT + p.id, p);
	},

	shopping: (projectId: Id) => read<KeptShopping>(SHOPPING + projectId)?.groups ?? null,
	keepShopping(projectId: Id, groups: ShoppingGroup[]) {
		if (mine()) write(SHOPPING + projectId, { at: Date.now(), groups } satisfies KeptShopping);
	},
	/** The projects whose list is here and has something on it, the last one seen first. */
	lists(): Project[] {
		return (kept.projects() ?? [])
			.map((project) => ({ project, list: read<KeptShopping>(SHOPPING + project.id) }))
			.filter(({ list }) => list?.groups.length)
			.sort((a, b) => b.list!.at - a.list!.at)
			.map(({ project }) => project);
	},

	/** For the ticks (features/shopping/ticks). They survive the end of a session. */
	unsent: <T>(name: string) => read<T>(PREFIX + 'unsent.' + name),
	keepUnsent: (name: string, value: unknown) => mine() && write(PREFIX + 'unsent.' + name, value),

	/**
	 * Safari deletes what a site has stored when it was not used for a week, and may under pressure.
	 * An installed app may ask to be spared; in a browser tab Firefox would bother with a question.
	 */
	askToStay() {
		if (!matchMedia('(display-mode: standalone)').matches) return;
		void navigator.storage?.persist?.().catch(() => {});
	},

	/** The session has ended by itself: nothing to read stays, only what still has to be sent. */
	lock() {
		remove((k) => k !== OWNER && !k.startsWith(PREFIX + 'unsent.'));
	},
	/** Signed out. */
	wipe() {
		owner = null;
		remove(() => true);
		for (const f of wiped) f();
	},
	/** Run when the unsent things may have changed: wiped, or written by another tab. */
	onChange(run: () => void) {
		wiped.add(run);
		window.addEventListener('storage', (e) => {
			if (e.key === null || e.key.startsWith(PREFIX + 'unsent.')) run();
		});
	},

	/**
	 * Wait for `ask`, which takes its answer over by itself, but not for long when there is a copy
	 * to show: `restore` shows it (`false`: there is none). A late answer still counts.
	 */
	meanwhile(ask: Promise<unknown>, restore: () => boolean): Promise<void> {
		return new Promise((resolve) => {
			const show = () => void (restore() && resolve());
			const timer = setTimeout(show, kept.away ? 0 : PATIENCE);
			void ask.finally(() => {
				clearTimeout(timer);
				resolve();
			});
		});
	}
};
