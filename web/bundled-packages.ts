/**
 * Writes the names of the npm packages whose code, styles or fonts are in the production build to
 * `.svelte-kit/bundled-packages.json`. `make licenses` collects the licence texts of exactly these
 * (internal/licenses/generate), so a development dependency is not named and a new one that reaches
 * the user is not missed.
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import type { Plugin } from 'vite';

/** Helpers the build tools put into the output themselves; their modules have no file. */
const HELPERS: [prefix: string, name: string][] = [
	['\0vite/', 'vite'],
	['\0rolldown/', 'rolldown']
];

/** The package a module belongs to, as its folder below the project: `node_modules/a/node_modules/b`. */
export function packageOf(id: string, root: string): string | null {
	const helper = HELPERS.find(([prefix]) => id.startsWith(prefix));
	if (helper) return `node_modules/${helper[1]}`;
	const path = id
		.replace(/^\0/, '')
		.replace(/[?#].*$/, '')
		.replaceAll('\\', '/');
	const at = path.lastIndexOf('/node_modules/');
	if (at < 0) return null;
	const [first, second] = path.slice(at + '/node_modules/'.length).split('/');
	const folder = `${path.slice(0, at)}/node_modules/${first.startsWith('@') ? `${first}/${second}` : first}`;
	return folder.startsWith(`${root}/`) ? folder.slice(root.length + 1) : folder;
}

/** The packages a style sheet takes in with `@import` or `@plugin`: they never become modules. */
export function importedByCss(css: string): string[] {
	const names = [...css.matchAll(/@(?:import|plugin)\s+(?:url\()?\s*['"]([^'"]+)['"]/g)]
		.map((m) => m[1])
		.filter((s) => !/^(?:[./#$]|[a-z]+:)/i.test(s));
	return names.map((s) =>
		s
			.split('/')
			.slice(0, s.startsWith('@') ? 2 : 1)
			.join('/')
	);
}

export function bundledPackages(file = '.svelte-kit/bundled-packages.json'): Plugin {
	const found = new Set<string>();
	let root = '';
	return {
		name: 'bee:bundled-packages',
		apply: 'build',
		enforce: 'pre',
		sharedDuringBuild: true,
		configResolved(config) {
			root = config.root.replaceAll('\\', '/');
		},
		transform: {
			filter: { id: /\.css(?:\?|$)/ },
			handler(code, id) {
				if (id.includes('/node_modules/')) return;
				for (const name of importedByCss(code)) found.add(`node_modules/${name}`);
			}
		},
		generateBundle(_, bundle) {
			// The server build of SvelteKit only makes index.html; nobody gets its code.
			if (this.environment.name === 'ssr') return;
			for (const part of Object.values(bundle)) {
				const ids =
					part.type === 'chunk'
						? Object.entries(part.modules)
								.filter(([, m]) => m.renderedLength > 0)
								.map(([id]) => id)
						: part.originalFileNames.map((name) => join(root, name));
				for (const id of ids) {
					const name = packageOf(id, root);
					if (name) found.add(name);
				}
			}
			const to = join(root, file);
			mkdirSync(dirname(to), { recursive: true });
			writeFileSync(to, JSON.stringify([...found].sort(), null, '\t') + '\n');
		}
	};
}
