<script lang="ts">
	/**
	 * The dependency graph as a map: drag to pan, wheel or pinch to zoom. The arrows are SVG,
	 * the cards are links on top of it (crisp text, reachable with the keyboard).
	 *
	 * With `?focus=EG2-1` it shows one task: its subtasks and what they wait for. There the order
	 * can also be made, by drawing an arrow from one card to the next (`GraphPort`).
	 *
	 * With `all` it shows all projects, each in a frame; the focus on one task is its project's graph.
	 */
	import { Focus, Info, Maximize, Minus, PanelRightOpen, Plus, Waypoints, X } from '@lucide/svelte';
	import { tick, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import {
		api,
		isRestricted,
		STATUS_CATEGORIES,
		type GraphDecision,
		type GraphOption,
		type Id,
		type TaskLink
	} from '$lib/api';
	import { ALL, projectHref } from '$lib/components/shell';
	import {
		Button,
		confirm,
		EmptyState,
		ErrorState,
		IconButton,
		PageHeader,
		Popover,
		ProjectMark,
		Spinner,
		StatusDot,
		Switch,
		TaskRef
	} from '$lib/components/ui';
	import { projectFilter } from '$lib/features/all/filter.svelte';
	import NoProject from '$lib/features/all/NoProject.svelte';
	import ProjectFilter from '$lib/features/all/ProjectFilter.svelte';
	import { projectColor } from '$lib/utils/projectColor';
	import { inPhoneFrame, phone } from '$lib/features/mobile/phone.svelte';
	import { t as core } from '$lib/i18n/index.svelte';
	import { currentProject } from '$lib/stores/projects.svelte';
	import { taskPanel } from '$lib/stores/taskPanel.svelte';
	import { tasks } from '$lib/stores/tasks.svelte';
	import { viewport } from '$lib/stores/viewport.svelte';
	import { Connector } from './connect.svelte';
	import {
		cardAt,
		FOCUS_H,
		FOCUS_W,
		focusFor,
		focusOn,
		focusTask,
		layoutFocus,
		portOf,
		step,
		verdict
	} from './focus';
	import FocusPicker from './FocusPicker.svelte';
	import { DependencyGraph } from './graph.svelte';
	import GraphCard from './GraphCard.svelte';
	import GraphPort from './GraphPort.svelte';
	import {
		chainOf,
		curve,
		layoutGraph,
		layoutProjects,
		neighbour,
		NODE_H,
		NODE_W,
		type Direction,
		type FramedLayout,
		type GraphLayout,
		type Placed
	} from './layout';
	import { graphHref } from './links';
	import { titleOf } from '$lib/features/task/title';
	import { decisionsFor, dependentsOf, forksOf, isTask, lineState, sizeOf } from './decisions';
	import ForkNode from './ForkNode.svelte';
	import { canEditIn } from '$lib/stores/allProjects.svelte';
	import { toast } from '$lib/stores/toasts.svelte';
	import { t } from './messages';
	import {
		COMPACT_ZOOM,
		COMPACT_ZOOM_FOCUS,
		fit,
		keepInSight,
		pullAlong,
		PAD_LYING,
		READABLE_ZOOM,
		READABLE_ZOOM_LYING,
		READABLE_ZOOM_PHONE,
		reveal,
		startAt,
		wheelMeaning,
		zoomAt,
		type View
	} from './view';

	let { all: everywhere = false }: { all?: boolean } = $props();

	const onPhone = inPhoneFrame();
	/** The frame of cards whose project is not on screen, or not visible at all. */
	const OTHERS = 'others';
	const graph = new DependencyGraph();
	const projectId = $derived(everywhere ? 0 : currentProject.project!.id);
	const focusRef = $derived(everywhere ? null : page.url.searchParams.get('focus'));
	/** One task with its finished steps is still a small picture; a whole project is not. */
	const includeDone = $derived.by(() => {
		const done = page.url.searchParams.get('done');
		return done === null ? focusRef !== null : done === '1';
	});
	$effect(() => graph.open(everywhere ? 'all' : projectId, includeDone));
	$effect(() => graph.connect());

	function go(change: (params: URLSearchParams) => void, replace: boolean) {
		const url = new URL(page.url.href);
		change(url.searchParams);
		return goto(url.pathname + url.search, { reset: false, replace });
	}
	function showDone(on: boolean) {
		void go((q) => {
			if (on === (focusRef !== null)) q.delete('done');
			else q.set('done', on ? '1' : '0');
		}, true);
	}

	// ── the task in focus ──
	const loaded = $derived(graph.loaded && (everywhere || tasks.isLoaded(projectId)));
	/** The cards in the picture; not those of other projects at its edge. */
	const count = $derived.by(() => {
		const n = loaded
			? layout.nodes.filter((x) => isTask(x.id) && !x.outside && isShown(x.id)).length
			: 0;
		return n > 0 ? t('graph.count', { count: n }) : null;
	});
	const parent = $derived.by(() => {
		if (!focusRef || !loaded) return null;
		const task = focusTask(focusRef, tasks.byRef, tasks.get);
		return task?.project_id === projectId ? task : null;
	});
	const parentId = $derived(parent?.id ?? null);
	const own = $derived(parentId === null ? [] : tasks.subtasksOf(parentId));
	const shown = $derived(own.filter((x) => includeDone || x.status_category !== 'done'));
	/**
	 * The decisions in the picture, as nodes and lines. In focus those on the task or its subtasks, and
	 * those its subtasks depend on: of the latter only the branches that lead here.
	 */
	const forks = $derived.by(() => {
		if (parentId === null)
			return forksOf(
				graph.decisions.filter(
					(d) =>
						!everywhere ||
						isShown(d.task.id, d.task) ||
						[...dependentsOf(d)].some((id) => isShown(id))
				)
			);
		const here = new Set(shown.map((x) => x.id));
		const mine = decisionsFor(parentId, here, graph.decisions);
		const hidden = new Set(own.filter((x) => !here.has(x.id)).map((x) => x.id));
		return forksOf(
			mine.decisions,
			// That the task in focus waits for its own decision shows on the task: the frame has no arrow into it.
			(id, d) => id !== parentId && !hidden.has(id) && (mine.held.has(d.id) || here.has(id))
		);
	});
	const focus = $derived.by(() => {
		if (parentId === null || shown.length === 0) return null;
		const extra = [...forks.nodes.keys()];
		return focusOn(
			parentId,
			[...shown.map((x) => x.id), ...extra],
			[...own.map((x) => x.id), ...extra],
			[...graph.edges, ...forks.lines]
		);
	});
	const inside = $derived(new Set(focus ? shown.map((x) => x.id) : []));
	/** What can be focused on. */
	const options = $derived(tasks.inProject(projectId).filter((x) => x.subtask_count > 0));
	const nodeOf = (id: Id): TaskLink | undefined => graph.nodes.get(id) ?? tasks.get(id);
	const nameOf = (id: Id): string => {
		const task = nodeOf(id);
		if (!task) return '';
		if (isRestricted(task)) return task.ref;
		return inside.has(id) ? task.title : titleOf(task);
	};

	function focusOnTask(ref: string | null) {
		arrived = null;
		void go((q) => (ref ? q.set('focus', ref) : q.delete('focus')), false);
	}
	/** The card one came from, still marked after going to its own task. */
	let arrived = $state<Id | null>(null);
	/** Where a card from outside leads: to the graph of its own task. */
	function outsideHref(task: TaskLink): string | undefined {
		const target = focusFor(task, tasks.parentOf);
		return target && target.id !== parentId ? graphHref(target.ref) : undefined;
	}

	// ── layout ──
	let frame = $state({ width: 0, height: 0 });
	let frameEl = $state<HTMLElement>();
	const lying = $derived(onPhone && phone.lying);
	const portrait = $derived(viewport.isMobile && !lying);
	/** Of all projects those that are switched on; a card of another one only where an arrow leads to it. */
	const isShown = (id: Id, task = graph.nodes.get(id)) =>
		!everywhere || (!!task && !isRestricted(task) && projectFilter.has(task.project_id));
	const lines = $derived([
		...(everywhere ? graph.edges.filter((e) => isShown(e.from) || isShown(e.to)) : graph.edges),
		...forks.lines
	]);
	const ids = $derived(
		everywhere
			? [...new Set(lines.flatMap((e) => [e.from, e.to]))].sort((a, b) => a - b)
			: [...graph.nodes.keys(), ...forks.nodes.keys()]
	);
	/** The project a node stands in: a decision in that of its task. */
	const projectIdOf = (id: Id): Id | null => {
		const task = isTask(id) ? graph.nodes.get(id) : forks.nodes.get(id)?.decision.task;
		return task && !isRestricted(task) ? task.project_id : null;
	};
	const frames = $derived(everywhere ? projectFrames() : []);
	function projectFrames(): { key: string; ids: Id[] }[] {
		const inProject = (projectId: Id) => ids.filter((id) => projectIdOf(id) === projectId);
		const shownIds = new Set(projectFilter.shown.map((p) => p.id));
		return [
			...projectFilter.shown.map((p) => ({ key: `${p.id}`, ids: inProject(p.id) })),
			{ key: OTHERS, ids: ids.filter((id) => !shownIds.has(projectIdOf(id) ?? 0)) }
		];
	}
	const projectOfFrame = (key: string) => projectFilter.shown.find((p) => `${p.id}` === key);
	const edgeList = (list: readonly { from: Id; to: Id }[]) =>
		list.map((e) => `${e.from}>${e.to}`).join();
	const shape = $derived(
		(focus
			? `${focus.parent}:${focus.linked}|${focus.loose}|${focus.before}|${focus.after}|${edgeList(focus.edges)}`
			: `${ids}|${edgeList(lines)}|${frames.map((f) => `${f.key}:${f.ids}`)}`) +
			`${portrait}${lying}`
	);
	const focusLayout = $derived.by(() => {
		void shape;
		return untrack(() => focus && layoutFocus(focus, portrait));
	});
	const layout: GraphLayout = $derived.by(() => {
		void shape;
		if (focusLayout) return focusLayout;
		return untrack(() => {
			const aspect = portrait ? 0.6 : lying ? 2.6 : 1.7;
			return everywhere ? layoutProjects(frames, lines, aspect) : layoutGraph(ids, lines, aspect);
		});
	});
	const framed = $derived(everywhere ? (layout as FramedLayout).frames : []);
	const cardW = $derived(focus ? FOCUS_W : NODE_W);
	const cardH = $derived(focus ? FOCUS_H : NODE_H);
	const boxOf = (n: Placed) => ({ ...n, ...sizeOf(n.id, { width: cardW, height: cardH }) });
	const keyOf = (n: Placed) => n.key ?? `${n.id}`;

	// ── view ──
	let view = $state.raw<View>({ x: 0, y: 0, k: 1 });
	/** Animate the next change (buttons, keys), not the finger or the wheel. */
	let glide = $state(false);
	const compact = $derived(view.k < (focus || lying ? COMPACT_ZOOM_FOCUS : COMPACT_ZOOM));

	/** Moved by hand: leave the picture where it is when an arrow is added. */
	let handled = false;

	function set(next: View, animated = false) {
		glide = animated;
		view = keepInSight(next, layout, frame);
	}
	function zoomBy(f: number) {
		handled = true;
		set(zoomAt(view, view.k * f, frame.width / 2, frame.height / 2), true);
	}
	/** In focus the picture is small enough to keep clear of the buttons at the bottom. */
	const room = $derived(
		focus
			? { ...frame, height: Math.max(frame.height - (portrait ? 72 : lying ? 0 : 52), 80) }
			: frame
	);
	/** The card to begin with where a phone cannot show all of them. */
	const first = $derived.by(() => {
		const inner = layout.nodes.filter((n) => !n.outside);
		const down = focusLayout?.vertical;
		return (inner.length ? inner : layout.nodes).toSorted((a, b) =>
			down ? a.y - b.y || a.x - b.x : a.x - b.x || a.y - b.y
		)[0];
	});
	function firstLook(): View {
		if (lying) {
			// Of all projects from the first one's name on, of one from its first card on.
			const [min, pad] = [READABLE_ZOOM_LYING, PAD_LYING];
			return everywhere || !first
				? fit(layout, room, min, pad)
				: startAt(boxOf(first), layout, room, min, pad);
		}
		return portrait && first
			? startAt(boxOf(first), layout, room, READABLE_ZOOM_PHONE)
			: fit(layout, room, READABLE_ZOOM);
	}
	function fitAll() {
		handled = false;
		set(fit(layout, room, undefined, lying ? PAD_LYING : undefined), true);
	}

	// The first look, and again for another project, another task or another set of tasks. In focus
	// the picture also follows the order as it takes shape.
	let shownFor = '';
	let shownLayout: GraphLayout | null = null;
	let shownRoom: { width: number; height: number } | null = null;
	$effect(() => {
		const key = `${everywhere ? projectFilter.shown.map((p) => p.id) : projectId}|${includeDone}|${parentId}|${portrait}|${lying}`;
		if (!loaded || !frameEl || layout.nodes.length === 0) return;
		if (focusRef && !focus) return;
		// What stands above the picture came or went with this very change, and the bound size only
		// follows a frame later: measured here, the picture is in its place from the start. Were it
		// put right later, it would slide away under a pointer that is about to draw an arrow.
		if (frame.width !== frameEl.clientWidth) frame.width = frameEl.clientWidth;
		if (frame.height !== frameEl.clientHeight) frame.height = frameEl.clientHeight;
		if (frame.width === 0) return;
		// Read before anything returns, so that a change of the height alone is noticed too.
		const space = room;
		const other = shownFor !== key;
		if (!other && (!focus || (shownLayout === layout && shownRoom === space))) return;
		untrack(() => {
			const again = shownFor !== '';
			shownFor = key;
			shownLayout = layout;
			shownRoom = space;
			if (other) handled = false;
			if (!handled) set(firstLook(), again);
			if (other && arrived !== null) focusCard(arrived);
		});
	});

	function focusCard(id: Id) {
		void tick().then(() =>
			frameEl
				?.querySelector<HTMLElement>(`:is(a, button)[data-node="${id}"]`)
				?.focus({ preventScroll: true })
		);
	}
	function show(id: Id, coveredRight = 0) {
		const n = layout.nodes.find((x) => x.id === id);
		if (n) set(reveal(view, boxOf(n), frame, coveredRight), true);
	}

	// The open task stays visible next to the panel.
	const openId = $derived.by(() => {
		const ref = taskPanel.ref;
		if (!ref) return null;
		for (const n of layout.nodes) if (nodeOf(n.id)?.ref === ref) return n.id;
		return null;
	});
	$effect(() => {
		const id = openId;
		if (id === null || frame.width === 0) return;
		// On a phone the panel covers everything. Elsewhere wait a frame for it to be there.
		if (untrack(() => viewport.isMobile)) return;
		const frameId = requestAnimationFrame(() => {
			const panel = document.querySelector<HTMLElement>('[role="dialog"]')?.offsetWidth ?? 0;
			show(id, Math.min(panel, frame.width - cardW));
		});
		return () => cancelAnimationFrame(frameId);
	});

	// ── highlight ──
	let hovered = $state<Id | null>(null);
	let focused = $state<Id | null>(null);
	const centre = $derived.by(() => {
		if (drawing) return null;
		const id = hovered ?? focused ?? openId ?? arrived;
		return id !== null && layout.nodes.some((n) => n.id === id) ? id : null;
	});
	const chain = $derived(centre === null ? null : chainOf(centre, focus?.reach ?? lines));
	const inChain = (id: Id) => id === centre || !!chain?.before.has(id) || !!chain?.after.has(id);
	/** An arrow from one project to another stands out: nobody sees it in either project's own list. */
	const crosses = (from: Id, to: Id) => {
		if (!everywhere) return false;
		const [a, b] = [projectIdOf(from), projectIdOf(to)];
		return a === null || b === null || a !== b;
	};
	function edgeKind(from: Id, to: Id): 'plain' | 'cross' | 'before' | 'after' | 'dim' {
		if (!chain) return crosses(from, to) ? 'cross' : 'plain';
		if (focus && to === parentId && !inside.has(from))
			return from === centre ? 'after' : chain.before.has(from) ? 'before' : 'dim';
		if (focus && from === parentId && !inside.has(to))
			return to === centre ? 'before' : chain.after.has(to) ? 'after' : 'dim';
		if ((to === centre || chain.before.has(to)) && chain.before.has(from)) return 'before';
		if ((from === centre || chain.after.has(from)) && chain.after.has(to)) return 'after';
		return 'dim';
	}
	const centreTask = $derived(centre === null ? undefined : nodeOf(centre));
	/** The same for a decision or one of its options. */
	const centreFork = $derived(centre === null ? undefined : forks.nodes.get(centre)?.decision);
	const tasksIn = (ids: ReadonlySet<Id>) => [...ids].filter(isTask).length;
	const settled = (id: Id) => {
		const n = nodeOf(id);
		return !!n && !isRestricted(n) && (n.status_category === 'done' || n.not_needed !== null);
	};
	/** Dimmed first, so that highlighted arrows lie on top. */
	const edges = $derived(
		layout.edges
			.map((e) => ({
				...e,
				kind: edgeKind(e.from, e.to),
				done: settled(e.from),
				branch: lineState(forks.nodes, e)
			}))
			.sort((a, b) => Number(a.kind !== 'dim') - Number(b.kind !== 'dim'))
	);
	const strokes = {
		plain: 'var(--edge)',
		cross: 'var(--muted)',
		dim: 'var(--edge)',
		before: 'var(--warning)',
		after: 'var(--info)'
	};

	/** Arrow heads of the branches of a decision. */
	const heads = { open: 'var(--accent)', chosen: 'var(--success)', lost: 'var(--edge)' };

	/** "Only this task" at the card one points at, in the graph of the whole project. */
	const offer = $derived.by(() => {
		const id = hovered ?? focused;
		if (focusRef || id === null || dragged) return null;
		const task = nodeOf(id);
		const at = layout.nodes.find((n) => n.id === id);
		const target = task && focusFor(task, tasks.parentOf);
		return at && target ? { at, target } : null;
	});

	// ── making the order: from the dot of a card to the task that comes next ──
	const connector = new Connector({ name: nameOf, changed: () => graph.reload() });
	const canConnect = $derived(!!focus && currentProject.canEdit);
	/** The arrow under the pointer; `to` is where it points in the picture. */
	let drawing = $state.raw<{ from: Id; to: { x: number; y: number }; over: Placed | null } | null>(
		null
	);
	let grabbed: { id: Id; pointer: number; x: number; y: number } | null = null;
	const judge = (from: Id, to: Id) => {
		const task = nodeOf(to);
		if (!task || isRestricted(task)) return 'none';
		return verdict(from, to, parentId, graph.edges);
	};
	const judged = $derived(drawing?.over ? judge(drawing.from, drawing.over.id) : ('none' as const));
	/** The arrow being drawn or saved, on top of the others. */
	const draft = $derived.by(() => {
		const from = drawing?.from ?? connector.saving?.from;
		const a = layout.nodes.find((n) => n.id === from && !n.outside);
		if (!a || !focusLayout) return null;
		const v = focusLayout.vertical;
		const over =
			drawing === null
				? layout.nodes.find((n) => n.id === connector.saving?.to)
				: judged === 'none'
					? null
					: drawing.over;
		const end = over
			? { x: over.x + (v ? FOCUS_W / 2 : 0), y: over.y + (v ? 0 : FOCUS_H / 2) }
			: drawing?.to;
		if (!end) return null;
		const start = portOf(a, v);
		return { path: curve([start, end], v), bad: judged === 'cycle' };
	});
	const problemAt = $derived.by(() => {
		const problem = connector.problem;
		const n = problem && !problem.inList && layout.nodes.find((x) => x.id === problem.to);
		return n ? { ...n, text: problem.text } : null;
	});

	/** Where the pointer is in the frame while an arrow is drawn. */
	let tip = { x: 0, y: 0 };
	function drawTo(e: PointerEvent) {
		if (!grabbed) return;
		const p = at(e);
		tip = p;
		if (!drawing) {
			if (Math.hypot(p.x - grabbed.x, p.y - grabbed.y) < 5) return;
			dragged = true;
			hovered = null;
			connector.problem = null;
			frameEl!.setPointerCapture(e.pointerId);
			requestAnimationFrame((now) => follow(now, now));
		}
		pointAt(grabbed.id);
	}
	function pointAt(from: Id) {
		const to = { x: (tip.x - view.x) / view.k, y: (tip.y - view.y) / view.k };
		drawing = { from, to, over: cardAt(layout, to, 12) };
	}
	/** At the edge the picture comes along, so an arrow reaches cards that are not on the screen. */
	function follow(before: number, now: number) {
		if (!drawing) return;
		const next = pullAlong(view, tip, layout, frame, Math.min(now - before, 50));
		if (next.x !== view.x || next.y !== view.y) {
			handled = true;
			set(next);
			pointAt(drawing.from);
		}
		requestAnimationFrame((later) => follow(now, later));
	}
	function letGo(drop: boolean) {
		const { from, over } = drawing ?? {};
		const meant = judged;
		grabbed = null;
		drawing = null;
		setTimeout(() => (dragged = false));
		// The server has the last word on circles, so it is asked and its answer is shown there.
		if (drop && from !== undefined && over && (meant === 'ok' || meant === 'cycle'))
			void connector.link(from, over.id);
	}

	/** The arrow one points at, with the button that takes it away. */
	let hotEdge = $state<string | null>(null);
	/** The one at the start of a press: the tap that brings the button up must not press it too. */
	let hotAtPress: string | null = null;
	const edgeKey = (target: EventTarget | null) =>
		(target as Element | null)?.closest?.('[data-edge]')?.getAttribute('data-edge') ?? null;
	const removable = $derived(
		canConnect && focusLayout
			? focusLayout.edges.filter((e) => {
					const waiting = isTask(e.from) ? nodeOf(e.to) : undefined;
					return waiting && !isRestricted(waiting) && waiting.project_id === projectId;
				})
			: []
	);

	// ── deciding right here ──
	const mayDecide = (d: GraphDecision) =>
		!isRestricted(d.task) &&
		(everywhere ? canEditIn(d.task.project_id) : currentProject.canEdit) &&
		(everywhere || d.task.project_id === projectId);

	async function choose(d: GraphDecision, option: GraphOption) {
		const title = option.title ?? '';
		const question = d.question ?? '';
		try {
			if (option.chosen) {
				const sure = await confirm({
					title: t('graph.choose.again', { question }),
					body: t('graph.choose.againText'),
					confirmLabel: t('graph.choose.againYes')
				});
				if (sure) await api.decisions.reopen(d.id);
			} else {
				const lost = new Set(d.options.flatMap((o) => (o === option ? [] : o.task_ids)));
				for (const id of option.task_ids) lost.delete(id);
				const freed = d.state === 'open' ? d.task_ids.length : 0;
				const facts = [
					option.task_ids.length
						? t('graph.choose.possible', { count: option.task_ids.length })
						: freed
							? ''
							: t('graph.choose.none'),
					lost.size ? t('graph.choose.lost', { count: lost.size }) : '',
					freed ? t('graph.choose.free', { count: freed }) : ''
				];
				const sure = await confirm({
					title: t('graph.choose.title', { title }),
					body: `${question} ${facts.filter(Boolean).join(' ')}`,
					confirmLabel: t('graph.choose.yes')
				});
				if (!sure) return;
				const before = d.options.find((o) => o.chosen);
				await api.decisions.decide(d.id, option.id);
				toast.success(t('graph.choose.done', { title }), {
					action: {
						label: core('common.undo'),
						run: async () => {
							await (before ? api.decisions.decide(d.id, before.id) : api.decisions.reopen(d.id));
							await graph.reload();
						}
					}
				});
			}
			await graph.reload();
		} catch (e) {
			toast.error(e);
		}
	}

	// ── pointer: drag to pan, two fingers to zoom ──
	const pointers = new Map<number, { x: number; y: number }>();
	let dragged = $state(false);
	let travelled = 0;

	const at = (e: PointerEvent | WheelEvent) => {
		const r = frameEl!.getBoundingClientRect();
		return { x: e.clientX - r.left, y: e.clientY - r.top };
	};
	function onpointerdown(e: PointerEvent) {
		if (e.button !== 0 || (e.target as Element).closest('[data-overlay]')) return;
		connector.problem = null;
		hotAtPress = hotEdge;
		if (grabbed) return;
		const port = (e.target as Element).closest('[data-port]');
		if (port && pointers.size === 0) {
			grabbed = { id: Number(port.getAttribute('data-port')), pointer: e.pointerId, ...at(e) };
			return;
		}
		if (pointers.size === 0) travelled = 0;
		pointers.set(e.pointerId, at(e));
	}
	function onpointermove(e: PointerEvent) {
		if (grabbed?.pointer === e.pointerId) return drawTo(e);
		const last = pointers.get(e.pointerId);
		if (!last) return;
		const now = at(e);
		if (pointers.size === 1) {
			travelled += Math.abs(now.x - last.x) + Math.abs(now.y - last.y);
			if (travelled < 5) return;
			if (!dragged) {
				dragged = true;
				hovered = null;
				handled = true;
				frameEl!.setPointerCapture(e.pointerId);
			}
			set({ ...view, x: view.x + now.x - last.x, y: view.y + now.y - last.y });
		} else {
			const other = [...pointers].find(([id]) => id !== e.pointerId)![1];
			dragged = true;
			handled = true;
			const before = Math.hypot(last.x - other.x, last.y - other.y);
			const after = Math.hypot(now.x - other.x, now.y - other.y);
			const mid = { x: (now.x + other.x) / 2, y: (now.y + other.y) / 2 };
			const moved = {
				...view,
				x: view.x + (now.x - last.x) / 2,
				y: view.y + (now.y - last.y) / 2
			};
			set(zoomAt(moved, moved.k * (after / Math.max(before, 1)), mid.x, mid.y));
		}
		pointers.set(e.pointerId, now);
	}
	function onpointerup(e: PointerEvent) {
		if (grabbed?.pointer === e.pointerId) return letGo(e.type === 'pointerup');
		pointers.delete(e.pointerId);
		// Cleared after the click that follows, so letting go does not open a card.
		if (pointers.size === 0 && dragged) setTimeout(() => (dragged = false));
	}
	function onclickcapture(e: MouseEvent) {
		if (!dragged) return;
		e.preventDefault();
		e.stopPropagation();
	}
	function onwheel(e: WheelEvent) {
		if ((e.target as Element).closest('[data-overlay]')) return;
		e.preventDefault();
		handled = true;
		const line = e.deltaMode === 1 ? 24 : 1;
		if (wheelMeaning(e) === 'zoom') {
			const p = at(e);
			const step = Math.max(-120, Math.min(120, e.deltaY * line));
			const speed = e.ctrlKey && Math.abs(e.deltaY) < 50 ? 0.01 : 0.0018;
			set(zoomAt(view, view.k * Math.exp(-step * speed), p.x, p.y));
		} else {
			set({ ...view, x: view.x - e.deltaX * line, y: view.y - e.deltaY * line });
		}
	}
	/** Not passive, or the page would scroll and zoom along. */
	function wheel(el: HTMLElement) {
		el.addEventListener('wheel', onwheel, { passive: false });
		return () => el.removeEventListener('wheel', onwheel);
	}

	const nodeId = (target: EventTarget | null): Id | null => {
		const el = (target as Element | null)?.closest?.('[data-node]');
		return el ? Number(el.getAttribute('data-node')) : null;
	};

	// ── keyboard ──
	const arrows: Record<string, Direction> = {
		ArrowLeft: 'left',
		ArrowRight: 'right',
		ArrowUp: 'up',
		ArrowDown: 'down'
	};
	function onkeydown(e: KeyboardEvent) {
		if (e.ctrlKey || e.metaKey || e.altKey) return;
		const id = nodeId(e.target);
		if (arrows[e.key] && id !== null) {
			e.preventDefault();
			const to = focusLayout
				? step(focusLayout, id, arrows[e.key])
				: neighbour(layout, id, arrows[e.key], everywhere);
			if (to !== null) focusCard(to);
		} else if (e.key === '+' || e.key === '=') zoomBy(1.3);
		else if (e.key === '-') zoomBy(1 / 1.3);
		else if (e.key === '0') fitAll();
	}
	function onfocusin(e: FocusEvent) {
		const id = nodeId(e.target);
		if (id === null || !(e.target as Element).matches(':focus-visible')) return;
		focused = id;
		arrived = null;
		show(id);
	}
	function onmouseover(e: MouseEvent) {
		if (dragged) return;
		hovered = nodeId(e.target);
		hotEdge = edgeKey(e.target);
		if (hovered !== null) arrived = null;
	}
	function onescape(e: KeyboardEvent) {
		if (e.key !== 'Escape' || (!grabbed && !connector.problem)) return;
		e.stopPropagation();
		connector.problem = null;
		if (grabbed) letGo(false);
	}
</script>

<svelte:window onkeydowncapture={onescape} />

{#snippet openParent(task: { ref: string; title: string })}
	<IconButton
		icon={PanelRightOpen}
		size="sm"
		class="lying:h-9"
		label={t('graph.focus.open', { title: task.title })}
		href={taskPanel.href(task.ref)}
	/>
{/snippet}

{#snippet zoomButtons()}
	<IconButton
		icon={Minus}
		size="sm"
		tooltipSide="top"
		label={t('graph.zoomOut')}
		shortcut="-"
		onclick={() => zoomBy(1 / 1.3)}
	/>
	<span class="w-10 text-center text-xs text-muted tabular lying:hidden">
		{Math.round(view.k * 100)}%
	</span>
	<IconButton
		icon={Plus}
		size="sm"
		tooltipSide="top"
		label={t('graph.zoomIn')}
		shortcut="+"
		onclick={() => zoomBy(1.3)}
	/>
	<span class="mx-0.5 h-5 w-px bg-line lying:mx-0" aria-hidden="true"></span>
	<IconButton
		icon={Maximize}
		size="sm"
		tooltipSide="top"
		label={t('graph.fit')}
		shortcut="0"
		onclick={fitAll}
	/>
{/snippet}

{#snippet legend()}
	{#each STATUS_CATEGORIES.filter((c) => c !== 'done' || includeDone) as c (c)}
		<span class="inline-flex items-center gap-1.5">
			<StatusDot category={c} size={12} />{core(`category.${c}`)}
		</span>
	{/each}
{/snippet}

<div class="flex h-full flex-col">
	<PageHeader
		title={parent?.title ?? core('nav.graph')}
		named={onPhone && (!parent || lying)}
		{count}
		description={viewport.isMobile || lying
			? undefined
			: !focusRef
				? t('graph.hint')
				: focus
					? t(canConnect ? 'graph.focus.hintEdit' : 'graph.focus.hint')
					: undefined}
	>
		{#snippet aside()}
			{#if parent}
				<TaskRef ref={parent.ref} />
				{@render openParent(parent)}
			{/if}
		{/snippet}
		{#snippet actions()}
			<Switch checked={includeDone} label={t('graph.showDone')} onchange={showDone} />
			{#if parent && lying}{@render openParent(parent)}{/if}
			{#if options.length || focusRef}
				<div class="flex items-center gap-1 sm:ml-2">
					<FocusPicker
						{options}
						current={parent}
						onpick={(task) => focusOnTask(task?.ref ?? null)}
					/>
					{#if parent && (viewport.isMobile || lying)}
						<IconButton icon={X} label={t('graph.focus.all')} onclick={() => focusOnTask(null)} />
					{:else if parent}
						<Button variant="ghost" icon={X} onclick={() => focusOnTask(null)}>
							{t('graph.focus.all')}
						</Button>
					{/if}
				</div>
			{/if}
			{#if lying}
				<!-- Nothing lies over the picture where it is so low. -->
				<div class="flex items-center">{@render zoomButtons()}</div>
				<Popover align="end" label={t('graph.legend')} class="p-3.5">
					{#snippet trigger(props)}
						<IconButton {...props} icon={Info} size="sm" label={t('graph.legend')} />
					{/snippet}
					<div class="flex flex-col gap-2.5 text-xs text-muted">{@render legend()}</div>
				</Popover>
			{/if}
		{/snippet}
		{#if everywhere}<ProjectFilter class="phone:-mx-4 phone:px-4" />{/if}
	</PageHeader>

	{#if everywhere && projectFilter.shown.length === 0}
		<NoProject />
	{:else if graph.error}
		<ErrorState error={graph.error} onretry={() => graph.reload()} />
	{:else if focusRef && loaded && !focus}
		{#if !parent}
			<EmptyState title={t('graph.focus.missing')} description={t('graph.focus.missingText')}>
				<Button variant="primary" onclick={() => focusOnTask(null)}>{t('graph.focus.all')}</Button>
			</EmptyState>
		{:else if own.length}
			<EmptyState
				title={t('graph.focus.allDone', { title: parent.title })}
				description={t('graph.focus.allDoneText')}
			>
				<Button variant="primary" onclick={() => showDone(true)}>{t('graph.showDone')}</Button>
			</EmptyState>
		{:else}
			<EmptyState
				title={t('graph.focus.noSubtasks', { title: parent.title })}
				description={t('graph.focus.noSubtasksText')}
			>
				<Button variant="primary" href={taskPanel.href(parent.ref)}>
					{t('graph.focus.open', { title: parent.title })}
				</Button>
			</EmptyState>
		{/if}
	{:else if !focusRef && loaded && layout.nodes.length === 0}
		<EmptyState
			title={graph.onlyDone ? t('graph.empty.open') : t('graph.empty.title')}
			description={graph.onlyDone ? t('graph.empty.openText') : t('graph.empty.text')}
		>
			<Button
				variant="primary"
				href={projectHref(everywhere ? ALL : currentProject.project!.key, 'board')}
			>
				{t('graph.toBoard')}
			</Button>
			{#if graph.onlyDone}
				<Button onclick={() => showDone(true)}>{t('graph.showDone')}</Button>
			{/if}
		</EmptyState>
	{:else}
		{#if focus && focus.edges.length === 0}
			<div
				class="mx-4 mb-4 flex items-center gap-3 rounded-xl border border-line bg-accent-soft/50 px-4 py-3 sm:mx-6 lg:mx-8"
			>
				<Waypoints
					size={22}
					strokeWidth={1.75}
					class="shrink-0 text-accent-text"
					aria-hidden="true"
				/>
				<div class="min-w-0">
					<h2 class="text-sm font-semibold text-fg">{t('graph.start.title')}</h2>
					<p class="text-[0.8125rem] text-pretty text-muted">
						{t(canConnect ? 'graph.start.text' : 'graph.start.read')}
					</p>
				</div>
			</div>
		{/if}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
		<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
		<section
			bind:this={frameEl}
			bind:clientWidth={frame.width}
			bind:clientHeight={frame.height}
			{@attach wheel}
			class="graph relative min-h-0 flex-1 touch-none overflow-hidden border-t border-line bg-sunken/50 outline-none {dragged
				? 'cursor-grabbing'
				: 'cursor-grab'}"
			aria-label={parent ? t('graph.focus.label', { title: parent.title }) : t('graph.label')}
			tabindex="0"
			style="--grid:{24 * view.k}px;--gx:{view.x}px;--gy:{view.y}px"
			{onpointerdown}
			{onpointermove}
			{onpointerup}
			onpointercancel={onpointerup}
			{onclickcapture}
			{onmouseover}
			onmouseleave={() => (hovered = hotEdge = null)}
			{onkeydown}
			{onfocusin}
			onfocusout={() => (focused = null)}
			onscroll={(e) => e.currentTarget.scrollTo(0, 0)}
		>
			{#if !loaded}
				<div class="flex h-full items-center justify-center"><Spinner size={24} /></div>
			{:else}
				<div
					class="absolute top-0 left-0 origin-top-left {glide
						? 'transition-transform duration-300 ease-out'
						: ''}"
					style="width:{layout.width}px;height:{layout.height}px;transform:translate({view.x}px,{view.y}px) scale({view.k})"
				>
					{#each framed as box (box.key)}
						{const project = $derived(projectOfFrame(box.key))}
						<div
							class="pointer-events-none absolute top-0 left-0 rounded-2xl border {project
								? ''
								: 'border-dashed border-line-strong'}"
							data-project-color={project ? projectColor(project) : undefined}
							style="width:{box.width}px;height:{box.height}px;transform:translate({box.x}px,{box.y}px);{project
								? 'border-color:color-mix(in oklab,var(--project) 55%,var(--line));background:color-mix(in oklab,var(--project-fill) 22%,transparent)'
								: ''}"
						>
							<h2
								class="flex h-12 items-center gap-[0.5em] px-5 font-semibold whitespace-nowrap text-fg"
								style="font-size:{14 / Math.min(Math.max(view.k, 0.5), 1)}px"
							>
								{#if project}
									<ProjectMark
										{project}
										as="chip"
										class="!h-auto !rounded-[0.3em] !px-[0.45em] !py-[0.1em] !text-[0.85em]"
									/>
								{/if}
								<span class="truncate">{project?.name ?? t('graph.others')}</span>
							</h2>
						</div>
					{/each}
					{#if focusLayout?.frame}
						{const box = $derived(focusLayout.frame)}
						<div
							class="pointer-events-none absolute top-0 left-0 rounded-2xl border border-line-strong bg-surface/60 transition-[transform,width,height] duration-200 ease-out"
							style="width:{box.width}px;height:{box.height}px;transform:translate({box.x}px,{box.y}px)"
							aria-hidden="true"
						></div>
					{/if}
					{#if focusLayout?.loose && focus?.edges.length}
						{const head = $derived(focusLayout.loose)}
						<p
							class="pointer-events-none absolute top-0 left-0 flex h-6 items-center gap-3 font-medium whitespace-nowrap text-muted"
							style="width:{head.width}px;transform:translate({head.x}px,{head.y}px);font-size:{13 /
								Math.min(Math.max(view.k, 0.55), 1)}px"
						>
							{t('graph.loose')}
							<span class="h-px flex-1 bg-line-strong" aria-hidden="true"></span>
						</p>
					{/if}
					{#key layout}
						<svg
							class="pointer-events-none absolute top-0 left-0 animate-fade-in overflow-visible"
							width={layout.width}
							height={layout.height}
							aria-hidden="true"
						>
							<defs>
								{#each Object.entries({ ...strokes, ...heads }) as [kind, color] (kind)}
									<marker
										id="graph-arrow-{kind}"
										viewBox="0 0 10 10"
										refX="9"
										refY="5"
										markerWidth={compact ? 13 : 9}
										markerHeight={compact ? 13 : 9}
										markerUnits="userSpaceOnUse"
										orient="auto"
									>
										<path d="M0.5,0.5 L9.5,5 L0.5,9.5 Z" fill={color} />
									</marker>
								{/each}
							</defs>
							{#each edges as e (`${e.from}>${e.to}`)}
								{const key = $derived(`${e.from}>${e.to}`)}
								{#if e.branch}
									{const toTask = $derived(isTask(e.to))}
									{const faint = $derived(e.kind === 'dim' ? 0.18 : e.branch === 'lost' ? 0.55 : 1)}
									<!-- Possible: dashed. Chosen: a solid line draws itself over it. -->
									<g
										opacity={faint}
										class="transition-opacity duration-500 motion-reduce:transition-none"
										data-branch={e.branch}
									>
										<path
											d={e.path}
											fill="none"
											stroke={e.branch === 'open' ? 'var(--accent)' : 'var(--edge)'}
											stroke-width={(e.kind === 'plain' || e.kind === 'dim' ? 1.75 : 2.75) *
												(compact ? 1.5 : 1)}
											stroke-dasharray="3 6"
											stroke-linecap="round"
											marker-end={toTask && e.branch !== 'chosen'
												? `url(#graph-arrow-${e.branch})`
												: undefined}
											class="transition-[stroke] duration-500 motion-reduce:transition-none"
										/>
										<path
											d={e.path}
											fill="none"
											stroke="var(--success)"
											stroke-width={(e.kind === 'plain' || e.kind === 'dim' ? 2.5 : 3.25) *
												(compact ? 1.4 : 1)}
											pathLength="1"
											stroke-dasharray="1 1"
											stroke-dashoffset={e.branch === 'chosen' ? 0 : 1}
											opacity={e.branch === 'chosen' ? 1 : 0}
											marker-end={toTask && e.branch === 'chosen'
												? 'url(#graph-arrow-chosen)'
												: undefined}
											class="transition-[stroke-dashoffset,opacity] duration-700 ease-out motion-reduce:transition-none"
											style={toTask ? 'transition-delay:350ms' : undefined}
										/>
									</g>
								{/if}
								{#if canConnect && !e.branch}
									<path
										d={e.path}
										data-edge={key}
										fill="none"
										stroke="transparent"
										stroke-width={18 / Math.max(view.k, 0.5)}
										class="cursor-pointer"
										style="pointer-events:stroke"
									/>
								{/if}
								{#if !e.branch}<path
										d={e.path}
										fill="none"
										stroke={strokes[e.kind]}
										stroke-width={((e.kind === 'plain' || e.kind === 'dim') && hotEdge !== key
											? 1.5
											: 2.5) * (compact ? 1.5 : 1)}
										stroke-dasharray={e.done ? '5 5' : undefined}
										opacity={e.kind === 'dim' ? 0.18 : 1}
										marker-end="url(#graph-arrow-{e.kind})"
										class="transition-opacity duration-200"
									/>{/if}
							{/each}
						</svg>
					{/key}
					{#each layout.nodes as n (keyOf(n))}
						{const task = $derived(nodeOf(n.id))}
						{const fork = $derived(forks.nodes.get(n.id))}
						{#if fork}
							<ForkNode
								id={n.id}
								node={fork}
								x={n.x}
								y={n.y}
								{compact}
								{nameOf}
								mark={!chain ? 'none' : n.id === centre ? 'focus' : inChain(n.id) ? 'chain' : 'dim'}
								canEdit={mayDecide(fork.decision)}
								onchoose={() => fork.kind === 'option' && void choose(fork.decision, fork.option)}
							/>
						{:else if task}
							<GraphCard
								{task}
								x={n.x}
								y={n.y}
								width={cardW}
								height={cardH}
								large={!!focus}
								{compact}
								bare={!!focus && !n.outside}
								outside={!n.outside
									? null
									: t(n.id === parentId ? 'graph.outside.parent' : 'graph.outside')}
								href={n.outside ? outsideHref(task) : undefined}
								onfollow={n.outside ? () => (arrived = n.id) : undefined}
								selected={openId === n.id}
								mark={!chain ? 'none' : n.id === centre ? 'focus' : inChain(n.id) ? 'chain' : 'dim'}
								drop={drawing?.over !== n || judged === 'none'
									? null
									: judged === 'cycle'
										? 'bad'
										: 'ok'}
							/>
							{#if canConnect && !n.outside && !isRestricted(task)}
								<GraphPort
									{task}
									x={n.x}
									y={n.y}
									k={view.k}
									vertical={portrait}
									{connector}
									lit={drawing ? drawing.from === n.id : centre === n.id}
									dim={!!chain && !inChain(n.id)}
									selectable={(id) => {
										const v = verdict(n.id, id, parentId, graph.edges);
										return v === 'ok' || v === 'cycle';
									}}
								/>
							{/if}
						{/if}
					{/each}

					{#each removable as e (`${e.from}>${e.to}`)}
						{const key = $derived(`${e.from}>${e.to}`)}
						<button
							type="button"
							data-edge={key}
							class="absolute top-0 left-0 z-10 -mt-3 -ml-3 flex size-6 items-center justify-center rounded-full border border-line-strong bg-raised text-muted shadow-sm transition-opacity outline-none hover:border-danger hover:text-danger-text focus-visible:opacity-100 focus-visible:ring-[3px] focus-visible:ring-ring touch:-mt-5 touch:-ml-5 touch:size-10 {hotEdge ===
								key && !drawing
								? 'opacity-100'
								: 'pointer-events-none opacity-0'}"
							style="transform:translate({e.mid.x}px,{e.mid.y}px) scale({1 /
								Math.max(view.k, 0.4)})"
							aria-label={t('graph.unlink', { from: nameOf(e.from), to: nameOf(e.to) })}
							title={t('graph.unlink', { from: nameOf(e.from), to: nameOf(e.to) })}
							onclick={(ev) => {
								if (ev.detail > 0 && hotAtPress !== key) return;
								hotEdge = null;
								void connector.unlink(e.from, e.to);
							}}
						>
							<X size={14} strokeWidth={2.25} aria-hidden="true" />
						</button>
					{/each}

					{#if draft}
						<svg
							class="pointer-events-none absolute top-0 left-0 z-10 overflow-visible"
							width="1"
							height="1"
							aria-hidden="true"
						>
							<defs>
								<marker
									id="graph-arrow-draft"
									viewBox="0 0 10 10"
									refX="9"
									refY="5"
									markerWidth="11"
									markerHeight="11"
									markerUnits="userSpaceOnUse"
									orient="auto"
								>
									<path
										d="M0.5,0.5 L9.5,5 L0.5,9.5 Z"
										fill={draft.bad ? 'var(--danger)' : 'var(--accent)'}
									/>
								</marker>
							</defs>
							<path
								d={draft.path}
								fill="none"
								stroke={draft.bad ? 'var(--danger)' : 'var(--accent)'}
								stroke-width="2.5"
								stroke-linecap="round"
								marker-end="url(#graph-arrow-draft)"
								class={connector.saving ? 'animate-pulse' : ''}
							/>
						</svg>
					{/if}

					{#if problemAt}
						<div
							role="alert"
							class="absolute top-0 left-0 z-20 w-64 origin-top-left rounded-lg border border-danger/40 bg-raised px-3 py-2 text-[0.8125rem] text-danger-text shadow-lg"
							style="transform:translate({problemAt.x}px,{problemAt.y + FOCUS_H + 8}px) scale({1 /
								view.k})"
						>
							{problemAt.text}
						</div>
					{/if}

					{#if offer}
						<a
							href={graphHref(offer.target.ref)}
							data-node={offer.at.id}
							draggable="false"
							class="absolute top-0 left-0 z-10 flex h-7 max-w-64 items-center gap-1.5 rounded-full border border-line-strong bg-raised px-2.5 text-xs font-medium text-fg shadow-md outline-none hover:bg-sunken focus-visible:ring-[3px] focus-visible:ring-ring"
							style="transform:translate({offer.at.x + NODE_W}px,{offer.at.y + NODE_H}px) scale({1 /
								view.k}) translate(calc(-100% + 8px),-9px);transform-origin:0 0"
							onclick={() => (arrived = offer.at.id)}
						>
							<Focus size={13} class="shrink-0 text-accent-text" aria-hidden="true" />
							<span class="truncate">{t('graph.focus.only', { title: offer.target.title })}</span>
						</a>
					{/if}
				</div>

				{#if !lying}
					<div
						data-overlay
						class="absolute right-3 bottom-3 flex cursor-auto items-center gap-0.5 rounded-lg border border-line bg-raised p-1 shadow-md"
					>
						{@render zoomButtons()}
					</div>
				{/if}

				<div
					class="pointer-events-none absolute bottom-3 left-3 flex max-w-[calc(100%-12rem)] items-center gap-3 rounded-lg border border-line bg-raised px-3 py-2 text-xs text-muted shadow-sm lying:bottom-[calc(0.5rem+var(--safe-bottom))] lying:gap-2.5 lying:px-2.5 lying:py-1 lying:shadow-xs {centreTask ||
					centreFork ||
					drawing
						? ''
						: 'max-md:hidden lying:hidden'}"
					aria-live={drawing ? 'polite' : undefined}
				>
					{#if drawing}
						<span class="font-medium {judged === 'cycle' ? 'text-danger-text' : 'text-fg'}">
							{judged === 'none' || !drawing.over
								? t('graph.drag')
								: t(`graph.drag.${judged}`, {
										from: nameOf(drawing.from),
										to: nameOf(drawing.over.id)
									})}
						</span>
					{:else if centreTask && chain}
						<span class="truncate font-medium text-fg">
							{nameOf(centreTask.id)}
						</span>
						<span class="inline-flex shrink-0 items-center gap-1.5">
							<span class="h-0.5 w-3.5 rounded-full bg-warning" aria-hidden="true"></span>
							{t('graph.waitsFor', { count: tasksIn(chain.before) })}
						</span>
						<span class="inline-flex shrink-0 items-center gap-1.5">
							<span class="h-0.5 w-3.5 rounded-full bg-info" aria-hidden="true"></span>
							{t('graph.unblocks', { count: tasksIn(chain.after) })}
						</span>
					{:else if centreFork && chain}
						<span class="truncate font-medium text-fg">
							{centreFork.question ?? t('graph.decision.elsewhere', { ref: centreFork.task.ref })}
						</span>
						<span class="shrink-0">
							{t('graph.decision.facts', {
								count: dependentsOf(centreFork).size
							})}
						</span>
					{:else}
						<span class="sr-only">{t('graph.legend')}</span>
						{@render legend()}
					{/if}
				</div>
			{/if}
		</section>
	{/if}
</div>

<style>
	.graph {
		--edge: color-mix(in oklch, var(--line-strong) 55%, var(--subtle));
		background-image: radial-gradient(circle, var(--line-strong) 1px, transparent 1px);
		background-size: var(--grid) var(--grid);
		background-position: var(--gx) var(--gy);
	}
	.graph:focus-visible {
		box-shadow: inset 0 0 0 2px var(--ring);
	}
</style>
