<script lang="ts">
	/**
	 * The timeline (Gantt-like) view of a project: tasks as rows, time from left to right.
	 *
	 * One scroll container holds everything; the time axis sticks to the top and the task
	 * column to the left, so nothing has to be kept in sync by script. Rows have a fixed height
	 * and only those near the viewport are rendered. Tasks come from the shared cache (live
	 * updates arrive by themselves), the dependencies from `GET /projects/{id}/timeline`.
	 *
	 * Editing: dragging (or the arrow keys) writes into `overrides`, which win over the cache
	 * while a change is under way; `commit` sends one `PATCH` with every date that changed.
	 *
	 * With `all` it shows all projects, one group each with its own target date.
	 */
	import { tick, untrack } from 'svelte';
	import { SvelteMap, SvelteSet } from 'svelte/reactivity';
	import { ChevronRight, Flag, CalendarOff } from '@lucide/svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, type DependencyEdge, type Id, type TaskSummary } from '$lib/api';
	import {
		Assignees,
		Avatar,
		Button,
		EmptyState,
		ErrorState,
		PageHeader,
		ProjectMark,
		Skeleton,
		StatusDot,
		toast
	} from '$lib/components/ui';
	import { projectFilter } from '$lib/features/all/filter.svelte';
	import NoProject from '$lib/features/all/NoProject.svelte';
	import ProjectFilter from '$lib/features/all/ProjectFilter.svelte';
	import TaskMark from '$lib/features/all/TaskMark.svelte';
	import { groupLabels } from '$lib/features/board/filters';
	import { mergeStatuses } from '$lib/features/board/merged';
	import { inPhoneFrame, phone } from '$lib/features/mobile/phone.svelte';
	import { formatDate, i18n, t } from '$lib/i18n/index.svelte';
	import { onLive, onLiveReconnect } from '$lib/stores/live.svelte';
	import { ALL, projectHref } from '$lib/components/shell';
	import { allProjects, canEditIn, projectOf, statusOf } from '$lib/stores/allProjects.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { session } from '$lib/stores/session.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import TaskTitle from '$lib/features/task/TaskTitle.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { errorMessage } from '$lib/utils/errors';
	import { peopleText } from '$lib/utils/assignees';
	import { notNeededText, waitText } from '$lib/features/decisions/need';
	import { tt } from './messages';
	import TimelineLegend from './TimelineLegend.svelte';
	import TimelineRow from './TimelineRow.svelte';
	import TimelineToolbar from './TimelineToolbar.svelte';
	import {
		applyDrag,
		barOf,
		buildRows,
		DAY_WIDTH,
		dateOfDay,
		dayOf,
		dayOfTimestamp,
		daySegments,
		drawDates,
		durationOf,
		extentOf,
		fitZoom,
		firstDay,
		GROUPS,
		GROUPS_OF_ALL,
		projectSpans,
		isFiltered,
		isWeekend,
		linkPath,
		linksOf,
		monthSegments,
		parseView,
		patchFor,
		quarterOf,
		quarterSegments,
		rangeOf,
		rowIndex,
		utcDate,
		weekday,
		weekSegments,
		writeView,
		type Bar,
		type Dates,
		type DragMode,
		type Range,
		type Segment,
		type ViewState,
		type Violation,
		type Zoom
	} from './model';

	let { all: everywhere = false }: { all?: boolean } = $props();

	const onPhone = inPhoneFrame();
	const lying = $derived(onPhone && phone.lying);
	const ROW = $derived(lying ? 32 : 38);
	const HEAD_TOP = $derived(lying ? 20 : 28);
	const HEAD_BOTTOM = $derived(lying ? 20 : 34);
	/** Where today and the target date are named. Lying there is no height for it: they stand in the top row. */
	const HEAD_LANE = $derived(lying ? 0 : 24);
	const HEADER = $derived(HEAD_TOP + HEAD_BOTTOM + HEAD_LANE);
	const OVERSCAN = 8;

	const shownProjects = $derived(everywhere ? projectFilter.shown : [currentProject.project!]);
	const scope = $derived(everywhere ? ('all' as const) : currentProject.project!.id);
	const canEditRow = (task: TaskSummary) =>
		everywhere ? canEditIn(task.project_id) : currentProject.canEdit;
	const canEdit = $derived(shownProjects.some((p) => p.role !== 'viewer'));
	const users = $derived(everywhere ? allProjects.peopleOf(shownProjects) : currentProject.users);
	const compact = $derived(viewport.isMobile || lying);
	const groups = $derived(everywhere ? GROUPS_OF_ALL : GROUPS);

	// ── view state, kept in the URL ─────────────────────────────────────────────

	// The search text is local so typing filters at once; the URL follows a moment later.
	const initialQ = page.url.searchParams.get('q') ?? '';
	let q = $state(initialQ);
	let writtenQ = initialQ;
	const urlView = $derived(parseView(page.url.searchParams, groups));
	/** On a phone the project's key needs its room where no heading names the project. */
	const leftWidth = $derived(
		!compact
			? 312
			: everywhere && urlView.group !== 'project'
				? lying
					? 176
					: 188
				: lying
					? 140
					: 148
	);
	const view = $derived<ViewState>({ ...urlView, q });
	$effect(() => {
		const fromUrl = urlView.q;
		untrack(() => {
			// Changed by navigation (back, a link), not by typing here.
			if (fromUrl !== writtenQ) q = writtenQ = fromUrl;
		});
	});

	let urlTimer: ReturnType<typeof setTimeout> | undefined;
	function setView(part: Partial<ViewState>) {
		if (part.zoom && part.zoom !== zoom) keepCentre();
		if (part.q !== undefined) q = part.q;
		const next = { ...view, ...part };
		clearTimeout(urlTimer);
		const write = () => {
			writtenQ = next.q.trim();
			const query = writeView(page.url.searchParams, next, groups).toString();
			void goto(page.url.pathname + (query ? '?' + query : ''), { replace: true, reset: false });
		};
		// Only typing is delayed.
		if (Object.keys(part).length === 1 && part.q !== undefined) urlTimer = setTimeout(write, 250);
		else write();
	}

	// ── data ────────────────────────────────────────────────────────────────────

	let edges = $state.raw<DependencyEdge[]>([]);
	let loaded = $state(false);
	let error = $state<unknown>(null);
	let seq = 0;

	async function loadEdges(of: Id | 'all') {
		const mine = ++seq;
		const timeline = await api.timeline.get(of, { includeDone: true });
		if (mine !== seq) return;
		tasks.setMany(timeline.tasks);
		edges = timeline.edges;
	}
	async function load() {
		const of = scope;
		error = null;
		try {
			const ids = of === 'all' ? allProjects.list.map((p) => p.id) : [of];
			await Promise.all([tasks.loadAll(ids), loadEdges(of)]);
			if (of !== scope) return;
			const extent = extentOf(bars.values(), target);
			const room = window.innerWidth - leftWidth - (viewport.isMobile ? 0 : 320);
			fitted = extent
				? fitZoom(extent.end - extent.start + 1, Math.max(room, 240) * 1.35)
				: 'weeks';
			loaded = true;
		} catch (e) {
			if (of === scope) error = e;
		}
	}
	$effect(() => {
		void scope;
		untrack(() => {
			loaded = false;
			void load();
		});
	});
	// One is taken into another project while all are on screen.
	const wanted = $derived(everywhere ? allProjects.list.map((p) => p.id).join() : '');
	$effect(() => {
		if (!wanted) return;
		untrack(() => {
			if (!loaded) return;
			void tasks.loadAll(allProjects.list.map((p) => p.id)).catch(() => {});
			reloadEdges();
		});
	});

	// Dependencies are not in the task cache: fetch them again when some task's details changed.
	let edgeTimer: ReturnType<typeof setTimeout> | undefined;
	function reloadEdges() {
		clearTimeout(edgeTimer);
		edgeTimer = setTimeout(() => void loadEdges(scope).catch(() => {}), 250);
	}
	onLive('task.detail_changed', (e) => {
		if (everywhere || e.project_id === scope) reloadEdges();
	});
	onLive('task.deleted', (e) => {
		if (everywhere || e.project_id === scope) reloadEdges();
	});
	onLiveReconnect(reloadEdges);

	let today = $state(dayOfTimestamp(new Date()));
	const targetOf = (p?: { target_date: string | null }) =>
		p?.target_date ? dayOf(p.target_date) : null;
	/** The last target date: the axis reaches that far. */
	const target = $derived(
		shownProjects.reduce<number | null>((last, p) => {
			const day = targetOf(p);
			return day === null ? last : Math.max(day, last ?? day);
		}, null)
	);
	/** Across the whole view for one project; of all of them each has a line in its own group. */
	const wholeTarget = $derived(everywhere ? null : target);

	/** Dates that are being dragged or typed, by task id. They win over the cache. */
	const overrides = new SvelteMap<Id, Dates>();
	const all = $derived(
		shownProjects
			.flatMap((p) => tasks.inProject(p.id))
			.map((task): TaskSummary => {
				const o = overrides.get(task.id);
				return o ? { ...task, ...o } : task;
			})
	);
	const byId = $derived(new Map(all.map((task) => [task.id, task])));
	const bars = $derived(
		new Map(all.map((task) => [task.id, barOf(task, today, targetOf(projectOf(task.project_id)))]))
	);

	const collapsed = new SvelteSet<string>();
	function toggle(key: string) {
		if (collapsed.has(key)) collapsed.delete(key);
		else collapsed.add(key);
	}

	const rows = $derived(
		buildRows(all, {
			statuses: everywhere ? mergeStatuses(shownProjects) : currentProject.statuses,
			projects: shownProjects,
			view,
			meId: session.user?.id ?? null,
			collapsed,
			// The saved dates, not the dragged ones: a row keeps its place until the drop.
			startOf: (task) => firstDay(tasks.get(task.id) ?? task)
		})
	);
	/** The target date of each project, over the rows of its group. */
	const targets = $derived(
		everywhere
			? projectSpans(rows).flatMap((s) => {
					const day = targetOf(s.project);
					return day === null ? [] : [{ ...s, day }];
				})
			: []
	);
	const topLevelCount = $derived(all.filter((task) => task.parent_id === null).length);

	// ── scale ───────────────────────────────────────────────────────────────────

	/** Without a zoom in the URL: the one at which the whole schedule fits, decided once it is loaded. */
	let fitted = $state<Zoom | null>(null);
	const zoom = $derived<Zoom>(view.zoom === 'auto' ? (fitted ?? 'weeks') : view.zoom);
	const dayWidth = $derived(DAY_WIDTH[zoom]);
	let drag = $state.raw<{
		id: Id;
		mode: DragMode | 'draw';
		/** The day under the pointer when it went down. */
		origin: number;
		base: TaskSummary;
		startX: number;
		moved: boolean;
	} | null>(null);
	/** The task being moved by keyboard, until its change is sent. */
	let nudged = $state<Id | null>(null);

	// While something is dragged the axis only grows, so nothing jumps under the pointer.
	let held: Range | null = null;
	let heldZoom = '';
	const range = $derived.by(() => {
		let r = rangeOf(bars.values(), today, target, zoom);
		const busy = drag !== null || overrides.size > 0;
		if (busy && held && heldZoom === zoom)
			r = { start: Math.min(r.start, held.start), end: Math.max(r.end, held.end) };
		held = r;
		heldZoom = zoom;
		return r;
	});
	const trackWidth = $derived((range.end - range.start + 1) * dayWidth);
	const x = (day: number) => (day - range.start) * dayWidth;

	const utcFormat = (options: Intl.DateTimeFormatOptions) =>
		new Intl.DateTimeFormat(i18n.tag, { ...options, timeZone: 'UTC' });
	const fmt = $derived({
		monthLong: utcFormat({ month: 'long', year: 'numeric' }),
		monthShort: utcFormat({ month: 'short', year: '2-digit' }),
		month: utcFormat({ month: 'short' }),
		weekday: utcFormat({ weekday: 'narrow' }),
		week: utcFormat({ day: 'numeric', month: 'short' })
	});

	interface Tick extends Segment {
		label: string;
		weekend?: boolean;
		today?: boolean;
		sub?: string;
	}
	const topTicks = $derived.by((): Tick[] => {
		if (zoom === 'quarter')
			return quarterSegments(range).map((s) => ({
				...s,
				label: `Q${quarterOf(s.unit)} ${utcDate(s.unit).getUTCFullYear()}`
			}));
		return monthSegments(range).map((s) => ({
			...s,
			label:
				s.days * dayWidth < 54
					? ''
					: (s.days * dayWidth < 130 ? fmt.monthShort : fmt.monthLong).format(utcDate(s.unit))
		}));
	});
	const bottomTicks = $derived.by((): Tick[] => {
		if (zoom === 'weeks')
			return daySegments(range).map((s) => ({
				...s,
				label: String(utcDate(s.start).getUTCDate()),
				sub: fmt.weekday.format(utcDate(s.start)),
				weekend: isWeekend(s.start),
				today: s.start === today
			}));
		if (zoom === 'months')
			return weekSegments(range).map((s) => ({
				...s,
				label: s.days === 7 ? fmt.week.format(utcDate(s.start)) : ''
			}));
		return monthSegments(range).map((s) => ({
			...s,
			label: s.days * dayWidth < 34 ? '' : fmt.month.format(utcDate(s.unit))
		}));
	});
	/** Vertical lines in the body: the fine ones (weeks, in the quarter view months) and the months. */
	const fineLines = $derived(
		(zoom === 'quarter' ? [] : weekSegments(range)).map((s) => x(s.start)).filter((v) => v > 0)
	);
	const monthLines = $derived(
		monthSegments(range)
			.map((s) => x(s.start))
			.filter((v) => v > 0)
	);
	const weekendStyle = $derived.by(() => {
		if (zoom === 'quarter') return '';
		const w = dayWidth;
		const shade = 'color-mix(in srgb, var(--sunken) 72%, transparent)';
		const offset = -((weekday(range.start) + 6) % 7) * w;
		return (
			`background-image:repeating-linear-gradient(to right, transparent 0 ${5 * w}px, ${shade} ${5 * w}px ${7 * w}px);` +
			`background-position:${offset}px 0;background-size:${7 * w}px 100%`
		);
	});

	// ── dependencies ────────────────────────────────────────────────────────────

	const index = $derived(rowIndex(rows, all));
	const links = $derived(linksOf(edges, (id) => byId.get(id)));
	/** For a task: the first dependency its dates contradict. */
	const violations = $derived.by(() => {
		const out = new Map<Id, { kind: Violation; ref: string }>();
		for (const l of links) {
			if (!l.violation || out.has(l.to)) continue;
			const blocker = byId.get(l.from);
			if (blocker) out.set(l.to, { kind: l.violation, ref: blocker.ref });
		}
		return out;
	});
	const startX = (b: Bar) =>
		b.kind === 'due' ? x(b.start!) + dayWidth / 2 - 9 : x(b.start!) + 1.5;
	const endX = (b: Bar) =>
		b.kind === 'due'
			? x(b.end!) + dayWidth / 2 + 9
			: Math.max(x(b.end! + 1) - 1.5, x(b.start!) + 7.5);
	const arrows = $derived.by(() => {
		const out: { key: string; d: string; bad: boolean }[] = [];
		for (const l of links) {
			const a = index.get(l.from);
			const b = index.get(l.to);
			const from = bars.get(l.from);
			const to = bars.get(l.to);
			if (a === undefined || b === undefined || a === b) continue;
			if (!from || !to || from.start === null || to.start === null) continue;
			out.push({
				key: `${l.from}-${l.to}`,
				d: linkPath(endX(from), a * ROW + ROW / 2, startX(to) - 5, b * ROW + ROW / 2, ROW),
				bad: l.violation !== null
			});
		}
		return out;
	});

	// ── scrolling and the window of rendered rows ───────────────────────────────

	let scroller = $state<HTMLDivElement>();
	let body = $state<HTMLDivElement>();
	let scrollTop = $state(0);
	let scrolledX = $state(false);
	let viewHeight = $state(600);

	function onscroll() {
		if (!scroller) return;
		scrollTop = scroller.scrollTop;
		scrolledX = scroller.scrollLeft > 0;
		if (hover) hover = null;
	}
	const first = $derived(Math.max(0, Math.floor(scrollTop / ROW / 4) * 4 - OVERSCAN));
	const last = $derived(
		Math.min(rows.length, Math.ceil((scrollTop + viewHeight) / ROW / 4) * 4 + OVERSCAN)
	);
	const visible = $derived(rows.slice(first, last).map((row, i) => ({ row, i: first + i })));
	const bodyHeight = $derived(Math.max(rows.length * ROW, viewHeight - HEADER));

	// Keep what is on screen where it is when the axis changes: after a zoom the day in the
	// middle stays in the middle, and when the axis grows to the left the content does not shift.
	let anchor: { day: number; offset: number } | null = null;
	let before: { start: number; width: number } | null = null;
	function keepCentre() {
		if (!scroller) return;
		const offset = (scroller.clientWidth - leftWidth) / 2;
		anchor = { day: range.start + (scroller.scrollLeft + offset) / dayWidth, offset };
	}
	$effect(() => {
		const start = range.start;
		const width = dayWidth;
		const el = scroller;
		if (!el) {
			before = null;
			return;
		}
		if (!before && !anchor) {
			// First paint: the beginning of the schedule if today is on screen with it, else today.
			const now = untrack(() => today);
			const extent = untrack(() => extentOf(bars.values(), target));
			const room = el.clientWidth - leftWidth;
			anchor =
				extent && extent.start < now && (now - extent.start + 3) * width < room * 0.6
					? { day: extent.start, offset: 2 * width }
					: { day: now, offset: room * 0.3 };
		}
		if (anchor) {
			el.scrollLeft = (anchor.day - start) * width - anchor.offset;
			anchor = null;
		} else if (before && before.width === width && before.start !== start) {
			el.scrollLeft += (before.start - start) * width;
		}
		before = { start, width };
	});

	function goToday() {
		if (!scroller) return;
		today = dayOfTimestamp(new Date());
		scroller.scrollTo({
			left: x(today) - (scroller.clientWidth - leftWidth) * 0.3,
			behavior: 'smooth'
		});
	}

	// ── editing ─────────────────────────────────────────────────────────────────

	function dayAt(clientX: number): number {
		if (!body) return today;
		const origin = body.getBoundingClientRect().left + leftWidth;
		return range.start + Math.floor((clientX - origin) / dayWidth);
	}

	const sending = new Set<Id>();
	const again = new Set<Id>();
	/** Send what `overrides` holds for the task: one PATCH, optimistic, rolled back on an error. */
	async function commit(id: Id) {
		const dates = overrides.get(id);
		const task = tasks.get(id);
		if (!dates || !task) {
			overrides.delete(id);
			return;
		}
		if (sending.has(id)) {
			// One request at a time per task; the newest dates go out when it is back.
			again.add(id);
			return;
		}
		const patch = patchFor(task, dates);
		if (!patch) {
			overrides.delete(id);
			return;
		}
		sending.add(id);
		const sent = dates;
		const focused = focusedPart();
		const request = tasks.update(id, patch, dates);
		// With new dates the row may move to another place in the list.
		void follow(id, focused);
		if (overrides.get(id) === sent) overrides.delete(id);
		try {
			await request;
		} catch (e) {
			again.delete(id);
			overrides.delete(id);
			toast.error(tt('tl.saveFailed'), { description: errorMessage(e) });
		} finally {
			sending.delete(id);
		}
		if (again.delete(id)) void commit(id);
	}

	/** Which part of a row has the focus: the bar or one of its handles. */
	function focusedPart(): { ref: string; part: string } | null {
		const el = document.activeElement;
		if (!(el instanceof HTMLElement) || !body?.contains(el)) return null;
		const ref = el.closest('[data-row]')?.getAttribute('data-row');
		if (!ref) return null;
		const handle = el.getAttribute('data-handle');
		if (handle) return { ref, part: `[data-handle="${handle}"]` };
		return el.hasAttribute('data-bar') ? { ref, part: '[data-bar]' } : null;
	}
	/**
	 * After a change: scroll to the task's row if it moved out of sight, and give the focus
	 * back (a row that changes its place in the list loses it).
	 */
	async function follow(id: Id, focused: { ref: string; part: string } | null) {
		await tick();
		const el = scroller;
		const row = index.get(id);
		if (!el || row === undefined) return;
		const top = row * ROW;
		const room = el.clientHeight - HEADER;
		if (top < el.scrollTop) el.scrollTop = top;
		else if (top + ROW > el.scrollTop + room) el.scrollTop = top + ROW - room;
		if (!focused) return;
		await tick();
		const active = document.activeElement;
		if (active && active !== document.body && body?.contains(active)) return;
		body
			?.querySelector<HTMLElement>(`[data-row="${focused.ref}"] ${focused.part}`)
			?.focus({ preventScroll: true });
	}

	let lastX = 0;
	let frame = 0;
	let suppressClick = false;

	function startDrag(e: PointerEvent, task: TaskSummary, mode: DragMode | 'draw') {
		// Fingers scroll; dates are changed with a mouse, a pen or the keyboard.
		if (!canEditRow(task) || e.button !== 0 || e.pointerType === 'touch') return;
		flushNudge();
		e.preventDefault();
		(e.currentTarget as HTMLElement).focus({ preventScroll: true });
		hover = null;
		clearTimeout(hoverTimer);
		lastX = e.clientX;
		drag = {
			id: task.id,
			mode,
			origin: dayAt(e.clientX),
			base: byId.get(task.id) ?? task,
			startX: e.clientX,
			moved: false
		};
		window.addEventListener('pointermove', onDragMove);
		window.addEventListener('pointerup', onDragEnd);
		window.addEventListener('pointercancel', cancelDrag);
		window.addEventListener('keydown', onDragKey, true);
		document.documentElement.classList.add(mode === 'move' ? 'tl-grabbing' : 'tl-resizing');
		frame = requestAnimationFrame(autoScroll);
	}
	function updateDrag() {
		const d = drag;
		if (!d || !d.moved) return;
		const day = dayAt(lastX);
		overrides.set(
			d.id,
			d.mode === 'draw'
				? drawDates(d.origin, day)
				: applyDrag(d.base, d.mode, day - d.origin, today)
		);
	}
	function onDragMove(e: PointerEvent) {
		const d = drag;
		if (!d) return;
		lastX = e.clientX;
		if (!d.moved && Math.abs(e.clientX - d.startX) < 4) return;
		if (!d.moved) drag = { ...d, moved: true };
		updateDrag();
	}
	/** Near the left or right edge the axis scrolls along while dragging. */
	function autoScroll() {
		const el = scroller;
		if (!drag || !el) return;
		if (drag.moved) {
			const rect = el.getBoundingClientRect();
			const edge = 48;
			const leftEdge = rect.left + leftWidth;
			let speed = 0;
			if (lastX > rect.right - edge) speed = Math.min(18, (lastX - (rect.right - edge)) / 3);
			else if (lastX < leftEdge + edge) speed = -Math.min(18, (leftEdge + edge - lastX) / 3);
			if (speed !== 0) {
				el.scrollLeft += speed;
				updateDrag();
			}
		}
		frame = requestAnimationFrame(autoScroll);
	}
	function stopDrag() {
		window.removeEventListener('pointermove', onDragMove);
		window.removeEventListener('pointerup', onDragEnd);
		window.removeEventListener('pointercancel', cancelDrag);
		window.removeEventListener('keydown', onDragKey, true);
		document.documentElement.classList.remove('tl-grabbing', 'tl-resizing');
		cancelAnimationFrame(frame);
	}
	function onDragEnd() {
		const d = drag;
		stopDrag();
		drag = null;
		if (!d) return;
		if (d.moved) {
			// The click that follows a drag must not open the task.
			suppressClick = true;
			setTimeout(() => (suppressClick = false));
		} else if (d.mode === 'draw') {
			overrides.set(d.id, drawDates(d.origin, d.origin));
		} else return;
		void commit(d.id);
		if (d.mode === 'draw') void focusBar(d.id);
	}
	function cancelDrag() {
		const d = drag;
		stopDrag();
		drag = null;
		if (d) overrides.delete(d.id);
	}
	function onDragKey(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		e.preventDefault();
		e.stopPropagation();
		cancelDrag();
	}
	$effect(() => () => {
		stopDrag();
		clearTimeout(urlTimer);
		clearTimeout(edgeTimer);
		clearTimeout(hoverTimer);
		flushNudge();
	});

	async function focusBar(id: Id) {
		await tick();
		body?.querySelector<HTMLElement>(`[data-bar="${id}"]`)?.focus({ preventScroll: true });
	}

	let nudgeTimer: ReturnType<typeof setTimeout> | undefined;
	function flushNudge() {
		clearTimeout(nudgeTimer);
		const id = nudged;
		nudged = null;
		if (id !== null) void commit(id);
	}
	function onRowKey(e: KeyboardEvent, task: TaskSummary, mode: DragMode | 'draw') {
		const arrow = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0;
		const activate = e.key === 'Enter' || e.key === ' ';
		if (mode === 'draw' ? !arrow && !activate : !arrow) return;
		if (!canEditRow(task) || e.altKey || e.ctrlKey || e.metaKey) return;
		e.preventDefault();
		if (nudged !== null && nudged !== task.id) flushNudge();
		const current = byId.get(task.id) ?? task;
		const step = arrow * (e.shiftKey ? 7 : 1);
		// A task without dates gets today as its due date; from then on the arrows move it.
		const dates = mode === 'draw' ? drawDates(today, today) : applyDrag(current, mode, step, today);
		overrides.set(task.id, dates);
		nudged = task.id;
		clearTimeout(nudgeTimer);
		nudgeTimer = setTimeout(flushNudge, 500);
		if (mode === 'draw') void focusBar(task.id);
		void tick().then(() => revealDay(mode === 'start' ? dates.planned_start_date : dates.due_date));
	}
	/** Scroll horizontally so that the day is on screen. */
	function revealDay(date: string | null) {
		if (!scroller || !date) return;
		const px = x(dayOf(date));
		const min = scroller.scrollLeft + 24;
		const max = scroller.scrollLeft + scroller.clientWidth - leftWidth - dayWidth - 24;
		if (px < min) scroller.scrollLeft -= min - px;
		else if (px > max) scroller.scrollLeft += px - max;
	}

	// A press that travelled is a drag (also on a bar that cannot be moved), not a click.
	let downX = 0;
	function openTask(e: MouseEvent, task: TaskSummary) {
		if (suppressClick || (e.detail > 0 && Math.abs(e.clientX - downX) > 4)) {
			e.preventDefault();
			return;
		}
		void taskPanel.open(task.ref);
	}

	// ── the card on hover, the dates while dragging ─────────────────────────────

	let hover = $state.raw<{ id: Id; left: number; row: number; above: boolean } | null>(null);
	let hoverTimer: ReturnType<typeof setTimeout> | undefined;
	function onHover(task: TaskSummary, el: HTMLElement | null) {
		clearTimeout(hoverTimer);
		if (!el || drag || !scroller || !body) {
			hover = null;
			return;
		}
		const show = () => {
			if (!scroller || !body || drag || !el.isConnected) return;
			const row = index.get(task.id) ?? 0;
			const rect = el.getBoundingClientRect();
			const origin = body.getBoundingClientRect().left;
			const cardWidth = 280;
			const min = scroller.scrollLeft + leftWidth + 8;
			const max = scroller.scrollLeft + scroller.clientWidth - cardWidth - 12;
			const left = Math.max(min, Math.min(rect.left - origin, max));
			const below = (row + 1) * ROW - scrollTop;
			hover = { id: task.id, left, row, above: below + 190 > viewHeight - HEADER };
		};
		hoverTimer = setTimeout(show, hover ? 80 : 380);
	}
	const hoverTask = $derived(hover ? byId.get(hover.id) : undefined);
	const hoverBar = $derived(hover ? bars.get(hover.id) : undefined);

	const activeId = $derived(drag?.moved ? drag.id : nudged);
	const tip = $derived.by(() => {
		if (activeId === null) return null;
		const task = byId.get(activeId);
		const bar = bars.get(activeId);
		const row = index.get(activeId);
		if (!task || !bar || row === undefined || bar.start === null || bar.end === null) return null;
		const parts: string[] = [];
		if (task.planned_start_date && !task.started_at)
			parts.push(formatDate(task.planned_start_date));
		if (task.due_date) parts.push(formatDate(task.due_date));
		let text = parts.join(' – ');
		if (parts.length === 1)
			text = task.due_date ? tt('tl.dueOn', { date: text }) : `${tt('tl.plannedStart')} ${text}`;
		const days = task.started_at ? null : durationOf(task);
		const centre =
			bar.kind === 'due' ? x(bar.start) + dayWidth / 2 : (x(bar.start) + x(bar.end + 1)) / 2;
		return {
			text,
			days,
			left: leftWidth + centre,
			top: row * ROW,
			below: row * ROW - scrollTop < 34
		};
	});

	const dayCount = (a: number, b: number) => Math.abs(a - b);
</script>

<svelte:window onfocus={() => (today = dayOfTimestamp(new Date()))} />

<div class="flex h-full flex-col">
	<p id="tl-bar-help" class="sr-only">{tt('tl.bar.help')}</p>
	<PageHeader
		title={t('nav.timeline')}
		named={onPhone}
		class={everywhere && onPhone ? '!pt-3' : ''}
		count={loaded && topLevelCount > 0 ? tt('tl.count', { count: topLevelCount }) : null}
	>
		{#if everywhere}<ProjectFilter small class="phone:-mx-4 phone:px-4" />{/if}
		<TimelineToolbar
			{view}
			{zoom}
			{compact}
			hasTarget={target !== null}
			{groups}
			{users}
			labels={groupLabels(shownProjects.flatMap((p) => p.labels))}
			onchange={setView}
			ontoday={goToday}
		/>
	</PageHeader>

	{#if shownProjects.length === 0}
		<NoProject />
	{:else if error}
		<ErrorState {error} onretry={load} />
	{:else if !loaded}
		<div
			class="flex flex-col gap-3 border-t border-line px-4 pt-5 sm:px-6 lg:px-8"
			aria-busy="true"
		>
			{#each [72, 54, 64, 40, 58, 46] as w, i (i)}
				<div class="flex items-center gap-6">
					<Skeleton class="h-4 w-56 phone:w-28" />
					<div style="width:{w / 2}%;margin-left:{i * 6}%">
						<Skeleton class="h-5 w-full rounded-md" />
					</div>
				</div>
			{/each}
		</div>
	{:else if topLevelCount === 0}
		<EmptyState title={tt('tl.empty.title')} description={tt('tl.empty.body')}>
			<Button
				variant="primary"
				href={projectHref(everywhere ? ALL : currentProject.project!.key, 'board')}
			>
				{t('nav.toBoard')}
			</Button>
		</EmptyState>
	{:else}
		<div class="relative min-h-0 flex-1 border-t border-line bg-surface">
			<div
				bind:this={scroller}
				bind:clientHeight={viewHeight}
				class={[
					'tl-scroller absolute inset-0 overflow-auto overscroll-x-contain lying:pb-safe',
					{ 'tl-scrolled': scrolledX }
				]}
				{onscroll}
				onpointerdowncapture={(e) => (downX = e.clientX)}
			>
				<div class="relative" style="width:{leftWidth + trackWidth}px">
					<!-- The time axis -->
					<div class="tl-head sticky top-0 z-30 flex bg-surface" style="height:{HEADER}px">
						<div
							class="tl-corner sticky left-0 z-40 flex shrink-0 items-end border-r border-b border-line bg-surface px-3 pb-1.5 lying:items-center lying:pb-0"
							style="width:{leftWidth}px"
						>
							<span class="text-xs font-medium text-subtle">{tt('tl.col.task')}</span>
						</div>
						<div class="relative border-b border-line" style="width:{trackWidth}px">
							<div class="absolute inset-x-0 top-0 flex" style="height:{HEAD_TOP}px">
								{#each topTicks as tick (tick.unit)}
									<div
										class="h-full shrink-0 border-l border-line first:border-l-0"
										style="width:{tick.days * dayWidth}px"
									>
										<span
											class="sticky inline-block px-2.5 pt-1.5 text-xs leading-5 font-semibold whitespace-nowrap text-fg lying:px-2 lying:pt-0"
											style="left:{leftWidth}px"
										>
											{tick.label}
										</span>
									</div>
								{/each}
							</div>
							<div
								class="absolute inset-x-0 flex border-t border-line"
								style="top:{HEAD_TOP}px;height:{HEAD_BOTTOM}px"
							>
								{#each bottomTicks as tick (tick.start)}
									<div
										class={[
											'tl-tick tabular',
											{
												'tl-tick-day': zoom === 'weeks',
												'tl-tick-weekend': tick.weekend,
												'tl-tick-today': tick.today
											}
										]}
										style="width:{tick.days * dayWidth}px"
									>
										{#if tick.sub && !lying}<span class="tl-tick-sub">{tick.sub}</span>{/if}
										<span class="tl-tick-label">{tick.label}</span>
									</div>
								{/each}
							</div>
							<!-- Today and the target date, named above their lines -->
							<div
								class="absolute inset-x-0 border-t border-line lying:border-t-0"
								style="top:{lying ? -2 : HEAD_TOP + HEAD_BOTTOM}px;height:{HEAD_LANE}px"
							>
								{#if wholeTarget !== null}
									<span
										class="tl-pill tl-pill-target"
										style="left:{x(wholeTarget) + dayWidth / 2}px"
									>
										<Flag size={11} strokeWidth={2.6} aria-hidden="true" />
										{tt('tl.target')} · {formatDate(dateOfDay(wholeTarget))}
									</span>
								{/if}
								<span class="tl-pill tl-pill-today" style="left:{x(today) + dayWidth / 2}px">
									{tt('tl.today')}
								</span>
							</div>
						</div>
					</div>

					<!-- Rows -->
					<div bind:this={body} class="relative" style="height:{bodyHeight}px">
						<div
							class="pointer-events-none absolute inset-y-0"
							style="left:{leftWidth}px;width:{trackWidth}px;{weekendStyle}"
							aria-hidden="true"
						>
							{#each fineLines as left (left)}
								<span class="tl-line tl-line-fine" style="left:{left}px"></span>
							{/each}
							{#each monthLines as left (left)}
								<span class="tl-line" style="left:{left}px"></span>
							{/each}
							{#if wholeTarget !== null}
								{const left = $derived(x(wholeTarget) + dayWidth / 2)}
								<span class="tl-after-zone" style="left:{left}px"></span>
								<span class="tl-line tl-line-target" style="left:{left}px"></span>
							{/if}
							{#each targets as s (s.project.id)}
								{const left = $derived(x(s.day) + dayWidth / 2)}
								{const place = $derived(
									`left:${left}px;top:${(s.from + 1) * ROW}px;bottom:auto;height:${(s.to - s.from - 1) * ROW}px`
								)}
								<span class="tl-after-zone" style={place}></span>
								<span class="tl-line tl-line-target" style={place}></span>
							{/each}
							<span class="tl-line tl-line-today" style="left:{x(today) + dayWidth / 2}px"></span>
						</div>

						<svg
							class="pointer-events-none absolute top-0"
							style="left:{leftWidth}px"
							width={trackWidth}
							height={bodyHeight}
							aria-hidden="true"
						>
							<defs>
								<marker
									id="tl-arrow"
									viewBox="0 0 6 8"
									markerWidth="6"
									markerHeight="8"
									refX="1"
									refY="4"
									orient="auto"
									markerUnits="userSpaceOnUse"
								>
									<path d="M0 0.5L5.5 4L0 7.5Z" class="tl-arrow-head" />
								</marker>
								<marker
									id="tl-arrow-bad"
									viewBox="0 0 6 8"
									markerWidth="6"
									markerHeight="8"
									refX="1"
									refY="4"
									orient="auto"
									markerUnits="userSpaceOnUse"
								>
									<path d="M0 0.5L5.5 4L0 7.5Z" class="tl-arrow-head tl-bad" />
								</marker>
							</defs>
							{#each arrows as arrow (arrow.key)}
								<path
									d={arrow.d}
									class={['tl-arrow', { 'tl-bad': arrow.bad }]}
									marker-end="url(#{arrow.bad ? 'tl-arrow-bad' : 'tl-arrow'})"
								/>
							{/each}
						</svg>

						{#each visible as { row, i } (row.key)}
							{#if row.type === 'group'}
								<div class="tl-group" style="top:{i * ROW}px;height:{ROW}px">
									<div class="tl-group-cell" style="width:{leftWidth}px">
										<button
											type="button"
											class="flex min-w-0 flex-1 items-center gap-2 rounded-sm py-1 text-left"
											aria-expanded={!row.collapsed}
											aria-label={row.collapsed ? tt('tl.expandGroup') : tt('tl.collapseGroup')}
											onclick={() => toggle(row.key)}
										>
											<ChevronRight
												size={14}
												strokeWidth={2.4}
												class="shrink-0 text-subtle transition-transform duration-150 {row.collapsed
													? ''
													: 'rotate-90'}"
												aria-hidden="true"
											/>
											{#if row.kind === 'project' && row.project}
												<ProjectMark project={row.project} as="chip" />
											{:else if row.kind === 'status' && row.status}
												<StatusDot category={row.status.category} color={row.status.color} />
											{:else if row.kind === 'assignee'}
												{#if row.users?.length}
													<Assignees users={row.users} size="xs" />
												{:else}
													<Avatar user={null} size="xs" />
												{/if}
											{:else}
												<CalendarOff size={14} class="shrink-0 text-subtle" aria-hidden="true" />
											{/if}
											<span class="truncate text-[0.8125rem] font-semibold text-fg">
												{row.kind === 'project'
													? row.project?.name
													: row.kind === 'status'
														? row.status?.name
														: row.kind === 'assignee'
															? row.users?.length
																? peopleText(row.users)
																: t('common.unassigned')
															: tt('tl.unscheduled')}
											</span>
											<span class="text-xs text-subtle tabular">{row.count}</span>
										</button>
									</div>
									{#if row.kind === 'project' && targetOf(row.project) !== null}
										{const day = $derived(targetOf(row.project)!)}
										<span
											class="tl-pill tl-pill-target tl-pill-group"
											style="left:{leftWidth + x(day) + dayWidth / 2}px"
										>
											<Flag size={11} strokeWidth={2.6} aria-hidden="true" />
											{tt('tl.target')} · {formatDate(dateOfDay(day))}
										</span>
									{/if}
									{#if row.kind === 'unscheduled' && canEdit && !row.collapsed && !viewport.isTouch}
										<span class="tl-group-hint" style="left:{leftWidth + 12}px">
											{tt('tl.unscheduledHint')}
										</span>
									{/if}
								</div>
							{:else}
								<TimelineRow
									{row}
									bar={bars.get(row.task.id)!}
									top={i * ROW}
									height={ROW}
									{leftWidth}
									firstDay={range.start}
									{dayWidth}
									canEdit={canEditRow(row.task)}
									underProject={view.group === 'project' && !row.unscheduled}
									{compact}
									{lying}
									active={activeId === row.task.id}
									violation={violations.get(row.task.id) ?? null}
									onstart={(e, mode) => startDrag(e, row.task, mode)}
									onkey={(e, mode) => onRowKey(e, row.task, mode)}
									onopen={(e) => openTask(e, row.task)}
									ontoggle={() => toggle(row.key)}
									onhover={(el) => onHover(row.task, el)}
								/>
							{/if}
						{/each}

						{#if rows.length === 0}
							<div class="sticky left-0 pt-10" style="width:{scroller?.clientWidth ?? 0}px">
								<EmptyState size="sm" title={tt('tl.empty.filtered')}>
									{#if isFiltered(view)}
										<Button
											onclick={() =>
												setView({
													q: '',
													mine: false,
													blocked: false,
													assignees: [],
													priorities: [],
													labels: []
												})}
										>
											{tt('tl.filter.clear')}
										</Button>
									{/if}
								</EmptyState>
							</div>
						{/if}

						{#if tip}
							<div
								class={['tl-tip tabular', { 'tl-tip-below': tip.below }]}
								style="left:{tip.left}px;top:{tip.top + (tip.below ? ROW : 0)}px"
								role="status"
							>
								{tip.text}
								{#if tip.days !== null}
									<span class="opacity-65">· {tt('tl.days', { count: tip.days })}</span>
								{/if}
							</div>
						{/if}

						{#if hover && hoverTask && hoverBar && !tip}
							{const task = $derived(hoverTask)}
							{const bar = $derived(hoverBar)}
							{const status = $derived(statusOf(task.status_id))}
							{const startedDay = $derived(
								task.started_at ? dayOfTimestamp(task.started_at) : null
							)}
							{const plannedDay = $derived(
								task.planned_start_date ? dayOf(task.planned_start_date) : null
							)}
							{const bad = $derived(violations.get(task.id))}
							<div
								class={['tl-card animate-fade-in', { 'tl-card-above': hover.above }]}
								style="left:{hover.left}px;top:{hover.above
									? hover.row * ROW + 4
									: (hover.row + 1) * ROW - 2}px"
							>
								<div class="flex items-center gap-2">
									<StatusDot category={task.status_category} color={status?.color} size={13} />
									<span class="text-xs font-medium text-muted">{status?.name}</span>
									<TaskMark {task} tip={false} class="ml-auto" />
								</div>
								<p class="mt-1 text-[0.8125rem] leading-snug font-semibold text-fg">
									<TaskTitle {task} wrap parentClass="text-muted font-medium" />
								</p>
								<dl class="tl-facts tabular">
									{#if plannedDay !== null}
										<dt>{tt('tl.plannedStart')}</dt>
										<dd>{formatDate(task.planned_start_date!)}</dd>
									{/if}
									{#if startedDay !== null}
										<dt>{tt('tl.started')}</dt>
										<dd>
											{formatDate(dateOfDay(startedDay))}
											{#if plannedDay !== null}
												<span class={startedDay > plannedDay ? 'text-warning-text' : 'text-muted'}>
													· {startedDay === plannedDay
														? tt('tl.startedOnPlan')
														: tt(startedDay > plannedDay ? 'tl.startedLate' : 'tl.startedEarly', {
																count: dayCount(startedDay, plannedDay)
															})}
												</span>
											{/if}
										</dd>
									{/if}
									{#if bar.due !== null}
										<dt>{tt('tl.due')}</dt>
										<dd>
											{formatDate(task.due_date!)}
											{#if bar.overdue}
												<span class="text-danger-text">
													· {tt('tl.overdueBy', { count: dayCount(today, bar.due) })}
												</span>
											{/if}
										</dd>
									{/if}
									{#if bar.kind === 'done' && bar.end !== null}
										<dt>{tt('tl.completed')}</dt>
										<dd>
											{formatDate(dateOfDay(bar.end))}
											{#if bar.late && bar.due !== null}
												<span class="text-danger-text">
													· {tt('tl.lateBy', { count: dayCount(bar.end, bar.due) })}
												</span>
											{/if}
										</dd>
									{/if}
									{#if task.subtask_count > 0}
										<dt>{tt('tl.subtasks')}</dt>
										<dd>{task.subtask_done_count} / {task.subtask_count}</dd>
									{/if}
								</dl>
								{#if task.not_needed || task.waiting_decisions.length}
									<p class="mt-2 border-t border-line pt-2 text-xs text-pretty text-muted">
										{task.not_needed
											? notNeededText(task.not_needed)
											: task.waiting_decisions.map(waitText).join(', ')}
									</p>
								{/if}
								{#if bad || bar.afterTarget}
									<ul
										class="mt-2 flex flex-col gap-1 border-t border-line pt-2 text-xs text-danger-text"
									>
										{#if bad}<li>{tt(`tl.violation.${bad.kind}`, { ref: bad.ref })}</li>{/if}
										{#if bar.afterTarget}
											<li>{tt(bar.kind === 'done' ? 'tl.afterTargetDone' : 'tl.afterTarget')}</li>
										{/if}
									</ul>
								{/if}
							</div>
						{/if}
					</div>
				</div>
			</div>
		</div>
		{#if !compact}
			<footer class="shrink-0 border-t border-line bg-canvas px-4 py-2.5 sm:px-6 lg:px-8">
				<TimelineLegend target={target !== null} />
			</footer>
		{/if}
	{/if}
</div>

<style>
	:global(html.tl-grabbing),
	:global(html.tl-grabbing *) {
		cursor: grabbing !important;
		user-select: none;
	}
	:global(html.tl-resizing),
	:global(html.tl-resizing *) {
		cursor: ew-resize !important;
		user-select: none;
	}

	.tl-scroller {
		scrollbar-width: auto;
	}
	.tl-head {
		box-shadow: 0 1px 0 var(--line);
	}
	/* A soft edge under the task column once the axis has moved. */
	.tl-scrolled .tl-corner,
	.tl-scrolled :global(.tl-cell),
	.tl-scrolled .tl-group-cell {
		box-shadow: 6px 0 10px -8px color-mix(in srgb, var(--fg) 45%, transparent);
	}

	/* ── axis ── */
	.tl-tick {
		display: flex;
		height: 100%;
		flex-shrink: 0;
		flex-direction: column;
		align-items: flex-start;
		justify-content: center;
		overflow: hidden;
		padding-left: 0.5rem;
		border-left: 1px solid var(--line);
		color: var(--muted);
		font-size: 0.6875rem;
		white-space: nowrap;
	}
	.tl-tick:first-child {
		border-left: 0;
	}
	.tl-tick-day {
		align-items: center;
		padding: 0;
		border-left-color: transparent;
		line-height: 1.15;
	}
	.tl-tick-sub {
		color: var(--subtle);
		font-size: 0.5625rem;
		font-weight: 500;
		text-transform: uppercase;
	}
	.tl-tick-label {
		font-weight: 500;
	}
	.tl-tick-day .tl-tick-label {
		display: inline-flex;
		min-width: 1.25rem;
		height: 1.125rem;
		align-items: center;
		justify-content: center;
		border-radius: 999px;
		color: var(--fg);
		font-size: 0.75rem;
	}
	.tl-tick-weekend .tl-tick-label,
	.tl-tick-weekend .tl-tick-sub {
		color: var(--subtle);
	}
	.tl-tick-today .tl-tick-label {
		background: var(--accent);
		color: var(--on-accent);
		font-weight: 700;
	}
	.tl-tick-today .tl-tick-sub {
		color: var(--accent-text);
		font-weight: 700;
	}

	.tl-pill {
		position: absolute;
		top: 3px;
		display: inline-flex;
		height: 18px;
		align-items: center;
		gap: 4px;
		padding: 0 7px;
		font-size: 0.6875rem;
		font-weight: 600;
		line-height: 1;
		white-space: nowrap;
	}
	.tl-pill-today {
		border-radius: 999px;
		background: var(--accent);
		color: var(--on-accent);
		transform: translateX(-50%);
	}
	.tl-pill-target {
		margin-left: -1px;
		border-radius: 0 999px 999px 0;
		background: var(--fg);
		color: var(--surface);
	}

	/* In the heading of a project's group, above its line. */
	.tl-pill-group {
		top: auto;
		bottom: 3px;
	}

	/* ── grid ── */
	.tl-line {
		position: absolute;
		top: 0;
		bottom: 0;
		width: 1px;
		background: var(--line);
	}
	.tl-line-fine {
		background: color-mix(in srgb, var(--line) 50%, transparent);
	}
	.tl-line-today {
		width: 2px;
		margin-left: -1px;
		background: var(--accent);
	}
	.tl-line-target {
		width: 2px;
		margin-left: -1px;
		background: var(--fg);
	}
	.tl-after-zone {
		position: absolute;
		top: 0;
		right: 0;
		bottom: 0;
		background: repeating-linear-gradient(
			-45deg,
			transparent 0 7px,
			color-mix(in srgb, var(--danger) 7%, transparent) 7px 8.5px
		);
	}

	.tl-arrow {
		fill: none;
		stroke: color-mix(in srgb, var(--muted) 62%, var(--surface));
		stroke-width: 1.5;
	}
	.tl-arrow.tl-bad {
		stroke: var(--danger);
		stroke-dasharray: 4 3;
	}
	.tl-arrow-head {
		fill: color-mix(in srgb, var(--muted) 62%, var(--surface));
	}
	.tl-arrow-head.tl-bad {
		fill: var(--danger);
	}

	/* ── group rows ── */
	.tl-group {
		position: absolute;
		left: 0;
		display: flex;
		width: 100%;
		border-bottom: 1px solid var(--line);
		background: color-mix(in srgb, var(--sunken) 55%, transparent);
	}
	.tl-group-cell {
		position: sticky;
		left: 0;
		z-index: 20;
		display: flex;
		flex-shrink: 0;
		align-items: center;
		padding: 0 0.625rem;
		border-right: 1px solid var(--line);
		background: color-mix(in srgb, var(--sunken) 55%, var(--surface));
	}
	.tl-group-hint {
		position: sticky;
		align-self: center;
		padding-left: 0.75rem;
		color: var(--subtle);
		font-size: 0.75rem;
		white-space: nowrap;
	}

	/* ── floating ── */
	.tl-tip {
		position: absolute;
		z-index: 25;
		padding: 3px 9px;
		border-radius: 999px;
		background: var(--fg);
		box-shadow: var(--shadow-md);
		color: var(--surface);
		font-size: 0.75rem;
		font-weight: 600;
		white-space: nowrap;
		transform: translate(-50%, calc(-100% + 3px));
		pointer-events: none;
	}
	.tl-tip-below {
		transform: translate(-50%, -3px);
	}
	.tl-card {
		position: absolute;
		z-index: 25;
		width: 280px;
		padding: 0.75rem 0.875rem;
		border: 1px solid var(--line);
		border-radius: var(--radius-lg);
		background: var(--raised);
		box-shadow: var(--shadow-lg);
		pointer-events: none;
	}
	.tl-card-above {
		transform: translateY(-100%);
	}
	.tl-facts {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0.1875rem 0.875rem;
		margin: 0.5rem 0 0;
		font-size: 0.75rem;
	}
	.tl-facts dt {
		color: var(--subtle);
	}
	.tl-facts dd {
		margin: 0;
		color: var(--fg);
	}
</style>
