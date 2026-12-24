import { defineConfig, devices } from '@playwright/test';

// End-to-end tests against the real binary (bin/beeproject, built by `make build`) with the dev
// login and the demo data of `beeproject seed`. Run them with `make e2e`.
const port = Number(process.env.E2E_PORT ?? 18082);
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
	testDir: './tests',
	outputDir: './test-results',
	fullyParallel: true,
	forbidOnly: !!process.env.CI,
	retries: 0,
	workers: process.env.E2E_WORKERS ? Number(process.env.E2E_WORKERS) : 4,
	timeout: 30_000,
	expect: { timeout: 7_000 },
	reporter: [['list'], ['html', { open: 'never', outputFolder: './playwright-report' }]],
	use: {
		baseURL,
		// The tests read the English interface; a new project gets English columns with it.
		locale: 'en-US',
		timezoneId: 'Europe/Berlin',
		viewport: { width: 1440, height: 900 },
		trace: 'retain-on-failure',
		screenshot: 'only-on-failure'
	},
	// `make e2e` runs Chromium; `make e2e E2E_BROWSER=firefox` (or webkit, or all) the others.
	projects: [
		{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
		{ name: 'firefox', use: { ...devices['Desktop Firefox'], viewport: { width: 1440, height: 900 } } },
		{ name: 'webkit', use: { ...devices['Desktop Safari'], viewport: { width: 1440, height: 900 } } }
	],
	webServer: {
		command: './start-server.sh',
		url: `${baseURL}/healthz`,
		reuseExistingServer: !!process.env.E2E_REUSE,
		timeout: 30_000,
		gracefulShutdown: { signal: 'SIGTERM', timeout: 5_000 },
		stdout: 'ignore',
		stderr: 'pipe' // only the start script's own complaints; the server's log is in test-results/server.log
	}
});
