import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';
import { bundledPackages } from './bundled-packages.ts';

const backend = process.env.BEE_BACKEND ?? 'http://localhost:8080';
const port = Number(process.env.BEE_VITE_PORT ?? 5173);

export default defineConfig({
	plugins: [
		// For the licence texts, see the file. First: it reads the style sheets before Tailwind does.
		bundledPackages(),
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// `$lib` as in SvelteKit 2 (Kit 3 prefers `#lib` subpath imports, which need file extensions).
			alias: { $lib: 'src/lib' },
			// An open tab notices a deploy; `mobile/PhoneSupport.svelte` offers to load it.
			version: { pollInterval: 10 * 60 * 1000 },
			// A single page app: the Go binary serves build/index.html for every unknown path.
			adapter: adapter({ pages: 'build', assets: 'build', fallback: 'index.html' })
		}),
		svelteTesting()
	],
	server: {
		port,
		strictPort: true,
		proxy: {
			'/api': { target: backend, changeOrigin: false },
			'/auth': { target: backend, changeOrigin: false },
			'/calendar': { target: backend, changeOrigin: false },
			'/licenses.txt': { target: backend, changeOrigin: false },
			'/guide': { target: backend, changeOrigin: false }
		}
	},
	test: {
		environment: 'jsdom',
		include: ['src/**/*.test.ts'],
		setupFiles: ['src/test/setup.ts'],
		restoreMocks: true
	}
});
