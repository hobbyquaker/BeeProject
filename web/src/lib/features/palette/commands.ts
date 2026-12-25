/** The built-in commands: do something, go somewhere, change the look, leave. */
import {
	CircleHelp,
	FolderPlus,
	House,
	Layers,
	Languages,
	ListChecks,
	LogOut,
	Monitor,
	Moon,
	Plus,
	Settings,
	ShieldUser,
	Sun
} from '@lucide/svelte';
import { ALL, allProjectViews, projectHref, type ProjectView } from '$lib/components/shell/nav';
import { signOut } from '$lib/components/shell/sign-out';
import { t as adminMessages } from '$lib/features/admin/messages';
import { newProject } from '$lib/features/projects/new-project.svelte';
import { setLocale, settingsMessages } from '$lib/features/settings';
import { shortcuts } from '$lib/features/shortcuts/registry.svelte';
import { i18n, LOCALE_NAMES, LOCALES, t as core, type Locale } from '$lib/i18n/index.svelte';
import { currentProject, projects } from '$lib/stores/projects.svelte';
import { session } from '$lib/stores/session.svelte';
import { tasks } from '$lib/stores/tasks.svelte';
import { theme } from '$lib/stores/theme.svelte';
import { t } from './messages';
import { newTask } from './new-task.svelte';
import { homeKeyFor, homeProjectKey } from './recent.svelte';
import { palette, type Command } from './sources.svelte';
import { hasWiki, wikiCommands } from './wiki-source';

const viewWords: Record<ProjectView, string> = {
	board: 'kanban tafel columns spalten karten cards',
	todo: 'todo next heute aufgabenliste as next als nächstes was tun',
	timeline: 'gantt zeitplan zeitstrahl termine schedule calendar kalender',
	graph: 'graph dependencies abhängigkeiten blocker netz',
	shopping: 'einkauf einkaufen einkaufsliste material shop buy kaufen',
	decisions: 'entscheidung entscheidungen fragen options optionen log',
	contractors:
		'handwerker dienstleister caterer location kosten costs angebote quotes contractors firmen',
	settings:
		'einstellungen members leute labels columns spalten preferences archive archivieren farbe colour color name währung currency'
};

const lookWords = {
	light: 'light hell tag day',
	dark: 'dark dunkel nacht night',
	system: 'system automatisch auto'
};
const localeWords: Record<Locale, string> = { de: 'deutsch german', en: 'englisch english' };

export function buildCommands(): Command[] {
	const key = homeProjectKey();
	const project = key
		? (projects.byKey(key) ?? (currentProject.key === key ? currentProject.project : null))
		: null;
	const out: Command[] = [];

	if (newTask.projects.length > 0)
		out.push({
			id: 'cmd:new-task',
			section: 'actions',
			label: t('cmd.newTask'),
			icon: Plus,
			shortcut: 'C',
			keywords: 'neu anlegen erstellen add create todo aufgabe task',
			run: () => newTask.open()
		});
	if (project) {
		const open = tasks
			.inProject(project.id)
			.reduce((n, x) => n + (x.status_category === 'done' ? 0 : x.open_decision_count), 0);
		out.push({
			id: 'cmd:review',
			section: 'actions',
			label: t('cmd.review'),
			hint: open > 0 ? t('cmd.review.open', { count: open }) : project.name,
			icon: ListChecks,
			keywords: 'entscheiden fragen durchgehen decide questions review',
			href: `${projectHref(project.key, 'decisions')}?review`
		});
	}
	out.push({
		id: 'cmd:new-project',
		section: 'actions',
		label: core('nav.newProject'),
		icon: FolderPlus,
		keywords: 'neu anlegen erstellen add create projekt project',
		run: () => newProject.open()
	});

	out.push({
		id: 'cmd:home',
		section: 'go',
		label: core('nav.overview'),
		icon: House,
		shortcut: 'G H',
		keywords: 'home start übersicht overview projekte',
		href: '/'
	});
	if (projects.list.length > 1)
		out.push({
			id: 'cmd:all',
			section: 'go',
			label: core('nav.allProjects'),
			icon: Layers,
			keywords: 'alle zusammen gesamt überall everything together board',
			href: projectHref(ALL)
		});
	if (project)
		for (const v of allProjectViews)
			out.push({
				id: `cmd:${v.view}`,
				section: 'go',
				label: core(v.label),
				hint: homeKeyFor(v.view) === ALL ? core('nav.allProjects') : project.name,
				icon: v.icon,
				shortcut: v.shortcut,
				keywords: viewWords[v.view],
				href: projectHref(homeKeyFor(v.view) ?? project.key, v.view)
			});

	const looks = { system: Monitor, light: Sun, dark: Moon } as const;
	for (const look of ['light', 'dark', 'system'] as const)
		out.push({
			id: `cmd:theme-${look}`,
			section: 'account',
			label: `${core('user.theme')}: ${core(`user.theme.${look}`)}`,
			icon: looks[look],
			checked: theme.preference === look,
			keywords: `theme design mode farben aussehen ${lookWords[look]}`,
			run: () => theme.set(look)
		});
	for (const locale of LOCALES)
		out.push({
			id: `cmd:lang-${locale}`,
			section: 'account',
			label: `${core('user.language')}: ${LOCALE_NAMES[locale]}`,
			icon: Languages,
			checked: i18n.locale === locale,
			keywords: `sprache language ${localeWords[locale]}`,
			run: () => setLocale(locale)
		});
	out.push(
		{
			id: 'cmd:my-settings',
			section: 'account',
			label: settingsMessages('title'),
			hint: settingsMessages('menuHint'),
			icon: Settings,
			keywords:
				'einstellungen settings profil e-mail mail benachrichtigungen notifications zusammenfassung digest zeitzone timezone preferences',
			href: '/settings'
		},
		...(session.user?.admin
			? [
					{
						id: 'cmd:admin',
						section: 'account' as const,
						label: adminMessages('title'),
						hint: adminMessages('menuHint'),
						icon: ShieldUser,
						keywords:
							'verwaltung administration admin einstellungen settings assistent assistant anbieter provider mailserver smtp version instanz instance',
						href: '/admin'
					}
				]
			: []),
		{
			id: 'cmd:shortcuts',
			section: 'account',
			label: t('cmd.shortcuts'),
			icon: CircleHelp,
			shortcut: '?',
			keywords: 'hilfe help tasten keyboard hotkeys kürzel',
			run: () => (shortcuts.helpOpen = true)
		},
		{
			id: 'cmd:sign-out',
			section: 'account',
			label: core('user.signOut'),
			icon: LogOut,
			keywords: 'logout abmelden ausloggen konto account',
			run: signOut
		}
	);
	if (hasWiki) out.push(...wikiCommands());
	return [...out, ...palette.extraCommands];
}
