/**
 * The typed API client for the whole contract (docs/api.md).
 *
 *   import { api, ApiError } from '$lib/api';
 *   const task = await api.tasks.update(id, { priority: 'high' });
 *
 * Every function rejects with `ApiError` (code, status, message, fields).
 */
import { assistant } from './assistant';
import { http, type RequestOptions } from './http';
import type * as T from './types';

export * from './types';
export type * from './assistant';
export { assistantEventsUrl, WRITE_ACCESS } from './assistant';
export {
	ApiError,
	isApiError,
	isUnreachable,
	serverNow,
	setUnauthorizedHandler,
	API_BASE
} from './http';
export type { ApiErrorCode } from './http';
export { LiveClient } from './sse';
export type { LiveStatus } from './sse';

type Sig = Pick<RequestOptions, 'signal'>;

const wikiPath = (path: string) => path.split('/').map(encodeURIComponent).join('/');

export const auth = {
	config: () => http.get<T.AuthConfig>('/auth/config', { absolute: true }),
	/** Where to send the browser to sign in through the identity provider. */
	loginUrl: (returnTo = '/') => '/auth/login?return_to=' + encodeURIComponent(returnTo),
	devLogin: (email: string, name: string) =>
		http.post<void>('/auth/dev-login', { email, name }, { absolute: true }),
	logout: () => http.post<void>('/auth/logout', undefined, { absolute: true }),
	/** Ends every session of the caller, this one included. */
	logoutAll: () => http.post<void>('/auth/logout-all', undefined, { absolute: true })
};

export const api = {
	/** The signed-in user. `quiet` suppresses the redirect to /login on 401. */
	me: (opts: { quiet?: boolean } = {}) => http.get<T.User>('/me', { quiet401: opts.quiet }),

	users: {
		list: () => http.get<T.User[]>('/users')
	},

	/** The signed-in user's own profile picture (D-25). Both answer with the user as it is now. */
	avatar: {
		/** The server cuts the centred square out of the image and scales it. */
		upload: (image: Blob) => {
			const form = new FormData();
			form.append('file', image, 'avatar');
			return http.put<T.User>('/me/avatar', form);
		},
		remove: () => http.delete<T.User>('/me/avatar'),
		/** True when the picture was uploaded here (and can be removed), not taken from the sign-in. */
		isUploaded: (user: Pick<T.User, 'avatar_url'>) =>
			!!user.avatar_url && !/^https?:/i.test(user.avatar_url)
	},

	/** What the administration page shows about the installation; admins only. */
	instance: (o?: Sig) => http.get<T.Instance>('/instance', o),

	/** The signed-in user's own settings: language, e-mails, the summary (D-29). */
	settings: {
		get: (o?: Sig) => http.get<T.UserSettings>('/me/settings', o),
		update: (data: T.UserSettingsUpdate) => http.patch<T.UserSettings>('/me/settings', data),
		/** Sends a message to the caller's own address. */
		testMail: () => http.post<void>('/me/settings/test-mail'),
		preview: (digest: 'daily' | 'weekly', o?: Sig) =>
			http.get<T.SummaryPreview>('/me/settings/summary-preview', { query: { digest }, ...o })
	},

	/** The calendar subscription: one secret link per person (item 99). */
	calendar: {
		get: (o?: Sig) => http.get<T.CalendarAnswer>('/me/calendar', o),
		/** A new link; the one before stops working. The only answer with the `url`. */
		create: () => http.post<T.CalendarAnswer>('/me/calendar'),
		update: (data: T.CalendarFeedUpdate) => http.patch<T.CalendarAnswer>('/me/calendar', data),
		remove: () => http.delete<void>('/me/calendar')
	},

	/** Notifications on the person's devices. */
	push: {
		get: (o?: Sig) => http.get<T.PushInfo>('/me/push', o),
		add: (data: T.PushDeviceCreate) => http.post<T.PushDevice>('/me/push/devices', data),
		/** The app was opened on a device. `not_found`: it gets no notifications (any more). */
		seen: (endpoint: string) => http.post<T.PushDevice>('/me/push/devices/seen', { endpoint }),
		remove: (id: T.Id) => http.delete<void>(`/me/push/devices/${id}`),
		test: (id: T.Id) => http.post<void>(`/me/push/devices/${id}/test`)
	},

	projects: {
		/** Active projects by default; `archived: true` lists only the archived ones. */
		list: (opts: { archived?: boolean } = {}) =>
			http.get<T.Project[]>('/projects', { query: { archived: opts.archived } }),
		/** The active projects, each with its statuses and labels. */
		details: (o?: Sig) =>
			http.get<T.ProjectDetail[]>('/projects', { query: { details: true }, ...o }),
		create: (data: T.ProjectCreate) => http.post<T.Project>('/projects', data),
		/** A new project made from this one, everything in it open again. */
		duplicate: (id: T.Id, data: T.ProjectDuplicate) =>
			http.post<T.Project>(`/projects/${id}/duplicate`, data),
		get: (id: T.Id, o?: Sig) => http.get<T.ProjectDetail>(`/projects/${id}`, o),
		update: (id: T.Id, data: T.ProjectUpdate) => http.patch<T.Project>(`/projects/${id}`, data),
		remove: (id: T.Id) => http.delete(`/projects/${id}`),
		setMember: (id: T.Id, userId: T.Id, role: T.Role) =>
			http.put<T.Member>(`/projects/${id}/members/${userId}`, { role }),
		removeMember: (id: T.Id, userId: T.Id) => http.delete(`/projects/${id}/members/${userId}`),
		costs: (id: T.Id, o?: Sig) => http.get<T.ProjectCosts>(`/projects/${id}/costs`, o),
		watch: (id: T.Id) => http.put<unknown>(`/projects/${id}/watch`),
		unwatch: (id: T.Id) => http.delete<unknown>(`/projects/${id}/watch`)
	},

	statuses: {
		create: (projectId: T.Id, data: T.StatusCreate) =>
			http.post<T.Status>(`/projects/${projectId}/statuses`, data),
		update: (id: T.Id, data: T.StatusUpdate) => http.patch<T.Status>(`/statuses/${id}`, data),
		reorder: (projectId: T.Id, ids: T.Id[]) =>
			http.put<T.Status[]>(`/projects/${projectId}/statuses/order`, { ids }),
		/** `moveTo` is required while tasks use the status. */
		remove: (id: T.Id, moveTo?: T.Id) =>
			http.delete(`/statuses/${id}`, { query: { move_to: moveTo } })
	},

	labels: {
		create: (projectId: T.Id, data: T.LabelCreate) =>
			http.post<T.Label>(`/projects/${projectId}/labels`, data),
		update: (id: T.Id, data: T.LabelUpdate) => http.patch<T.Label>(`/labels/${id}`, data),
		remove: (id: T.Id) => http.delete(`/labels/${id}`)
	},

	trash: {
		list: (projectId: T.Id, o?: Sig) =>
			http.get<T.TrashedTask[]>(`/projects/${projectId}/trash`, o),
		/** `undo`: right after deleting; the task gets its old place back. */
		restore: (taskId: T.Id, opts: { undo?: boolean } = {}) =>
			http.post<T.Task>(`/trash/${taskId}/restore`, opts),
		/** For good; owners only. */
		purge: (taskId: T.Id) => http.delete(`/trash/${taskId}`)
	},

	tasks: {
		list: (
			projectId: T.Id,
			opts: { includeSubtasks?: boolean; includeDone?: boolean } & Sig = {}
		) =>
			http.get<T.TaskSummary[]>(`/projects/${projectId}/tasks`, {
				query: { include_subtasks: opts.includeSubtasks, include_done: opts.includeDone },
				signal: opts.signal
			}),
		/** Of all active projects of the caller, in one list. */
		listAll: (opts: { includeSubtasks?: boolean; includeDone?: boolean } & Sig = {}) =>
			http.get<T.TaskSummary[]>('/tasks', {
				query: { include_subtasks: opts.includeSubtasks, include_done: opts.includeDone },
				signal: opts.signal
			}),
		create: (projectId: T.Id, data: T.TaskCreate) =>
			http.post<T.Task>(`/projects/${projectId}/tasks`, data),
		get: (id: T.Id, o?: Sig) => http.get<T.Task>(`/tasks/${id}`, o),
		byRef: (ref: string, o?: Sig) =>
			http.get<T.Task>(`/tasks/by-ref/${encodeURIComponent(ref)}`, o),
		update: (id: T.Id, data: T.TaskUpdate) => http.patch<T.Task>(`/tasks/${id}`, data),
		move: (id: T.Id, data: T.TaskMove) => http.post<T.TaskSummary>(`/tasks/${id}/move`, data),
		/** Into the trash. */
		remove: (id: T.Id) => http.delete(`/tasks/${id}`),
		addDependency: (id: T.Id, blockedById: T.Id) =>
			http.post<T.Task>(`/tasks/${id}/dependencies`, { blocked_by_id: blockedById }),
		removeDependency: (id: T.Id, blockedById: T.Id) =>
			http.delete<T.Task>(`/tasks/${id}/dependencies/${blockedById}`),
		/** The task is only needed if this option of a decision is chosen. */
		addOption: (id: T.Id, optionId: T.Id) =>
			http.post<T.Task>(`/tasks/${id}/option-dependencies`, { option_id: optionId }),
		removeOption: (id: T.Id, optionId: T.Id) =>
			http.delete<T.Task>(`/tasks/${id}/option-dependencies/${optionId}`),
		/** The task waits until the decision is taken, whatever is chosen. */
		addDecision: (id: T.Id, decisionId: T.Id) =>
			http.post<T.Task>(`/tasks/${id}/decision-dependencies`, { decision_id: decisionId }),
		removeDecision: (id: T.Id, decisionId: T.Id) =>
			http.delete<T.Task>(`/tasks/${id}/decision-dependencies/${decisionId}`),
		watch: (id: T.Id) => http.put<T.WatchState>(`/tasks/${id}/watch`),
		/** Remembered: being involved does not start it again, a new assignment or mention does. */
		unwatch: (id: T.Id) => http.delete<T.WatchState>(`/tasks/${id}/watch`),
		search: (q: string, opts: { projectId?: T.Id; limit?: number } & Sig = {}) =>
			http.get<T.TaskSummary[]>('/search', {
				query: { q, project_id: opts.projectId, limit: opts.limit },
				signal: opts.signal
			})
	},

	comments: {
		list: (taskId: T.Id, o?: Sig) => http.get<T.Comment[]>(`/tasks/${taskId}/comments`, o),
		create: (taskId: T.Id, body: string) =>
			http.post<T.Comment>(`/tasks/${taskId}/comments`, { body }),
		update: (id: T.Id, body: string) => http.patch<T.Comment>(`/comments/${id}`, { body }),
		remove: (id: T.Id) => http.delete(`/comments/${id}`)
	},

	activity: {
		list: (taskId: T.Id, o?: Sig) => http.get<T.Activity[]>(`/tasks/${taskId}/activity`, o)
	},

	attachments: {
		/** Without `taskId` the upload is an inline image for markdown, not listed on a task. */
		upload: (projectId: T.Id, file: File, taskId?: T.Id, o?: Sig) => {
			const form = new FormData();
			form.append('file', file, file.name);
			if (taskId !== undefined) form.append('task_id', String(taskId));
			return http.post<T.Attachment>(`/projects/${projectId}/attachments`, form, o);
		},
		remove: (id: T.Id) => http.delete(`/attachments/${id}`),
		rawUrl: (id: T.Id) => `/api/v1/attachments/${id}/raw`,
		/** The markdown that embeds an uploaded file: an image, or a link for anything else. */
		markdown: (a: T.Attachment) => {
			// What a picture is called is its alternative text, and "jpg" says nothing about it.
			const label = a.is_image ? a.filename.replace(/(?<=.)\.\w{1,5}$/, '') : a.filename;
			// A bracket in the name would end the text early.
			const name = label.replace(/[\\[\]`]/g, '\\$&');
			return `${a.is_image ? '!' : ''}[${name}](${a.url})`;
		}
	},

	todo: {
		/** `'all'`: one ranking over all active projects of the caller. */
		get: (scope: T.Id | 'all', opts: { assignee?: 'me' | 'unassigned' | T.Id } & Sig = {}) =>
			http.get<T.Todo>(scope === 'all' ? '/todo' : `/projects/${scope}/todo`, {
				query: { assignee: opts.assignee },
				signal: opts.signal
			})
	},

	graph: {
		get: (scope: T.Id | 'all', opts: { includeDone?: boolean } & Sig = {}) =>
			http.get<T.Graph>(scope === 'all' ? '/graph' : `/projects/${scope}/graph`, {
				query: { include_done: opts.includeDone },
				signal: opts.signal
			})
	},

	timeline: {
		get: (scope: T.Id | 'all', opts: { includeDone?: boolean } & Sig = {}) =>
			http.get<T.Timeline>(scope === 'all' ? '/timeline' : `/projects/${scope}/timeline`, {
				query: { include_done: opts.includeDone },
				signal: opts.signal
			})
	},

	shopping: {
		list: (taskId: T.Id, o?: Sig) =>
			http.get<T.ShoppingItem[]>(`/tasks/${taskId}/shopping-items`, o),
		create: (taskId: T.Id, data: T.ShoppingItemCreate) =>
			http.post<T.ShoppingItem>(`/tasks/${taskId}/shopping-items`, data),
		update: (id: T.Id, data: T.ShoppingItemUpdate, o?: Sig) =>
			http.patch<T.ShoppingItem>(`/shopping-items/${id}`, data, o),
		move: (id: T.Id, beforeId: T.Id | null) =>
			http.post<T.ShoppingItem>(`/shopping-items/${id}/move`, { before_id: beforeId }),
		remove: (id: T.Id) => http.delete(`/shopping-items/${id}`),
		overview: (projectId: T.Id, opts: { state?: T.ShoppingState[] } & Sig = {}) =>
			http.get<T.ShoppingOverview>(`/projects/${projectId}/shopping`, {
				query: { state: opts.state?.length ? opts.state : undefined },
				signal: opts.signal
			})
	},

	decisions: {
		list: (taskId: T.Id, o?: Sig) => http.get<T.Decision[]>(`/tasks/${taskId}/decisions`, o),
		create: (taskId: T.Id, data: T.DecisionCreate) =>
			http.post<T.Decision>(`/tasks/${taskId}/decisions`, { options: [], ...data }),
		update: (id: T.Id, data: T.DecisionUpdate) => http.patch<T.Decision>(`/decisions/${id}`, data),
		remove: (id: T.Id) => http.delete(`/decisions/${id}`),
		addOption: (id: T.Id, data: T.DecisionOptionInput) =>
			http.post<T.Decision>(`/decisions/${id}/options`, data),
		updateOption: (optionId: T.Id, data: Partial<T.DecisionOptionInput>) =>
			http.patch<T.Decision>(`/decision-options/${optionId}`, data),
		removeOption: (optionId: T.Id) => http.delete<T.Decision>(`/decision-options/${optionId}`),
		reorderOptions: (id: T.Id, ids: T.Id[]) =>
			http.put<T.Decision>(`/decisions/${id}/options/order`, { ids }),
		decide: (id: T.Id, optionId: T.Id, rationale?: string | null) =>
			http.post<T.Decision>(`/decisions/${id}/decide`, { option_id: optionId, rationale }),
		reopen: (id: T.Id) => http.post<T.Decision>(`/decisions/${id}/reopen`),
		forProject: (projectId: T.Id, opts: { state?: T.DecisionState | 'all' } & Sig = {}) =>
			http.get<T.ProjectDecision[]>(`/projects/${projectId}/decisions`, {
				query: { state: opts.state },
				signal: opts.signal
			})
	},

	contractors: {
		list: (opts: { q?: string } & Sig = {}) =>
			http.get<T.Contractor[]>('/contractors', {
				query: { q: opts.q || undefined },
				signal: opts.signal
			}),
		create: (data: T.ContractorCreate) => http.post<T.Contractor>('/contractors', data),
		update: (id: T.Id, data: T.ContractorUpdate) =>
			http.patch<T.Contractor>(`/contractors/${id}`, data),
		/** 409 `conflict` while commissions use it. */
		remove: (id: T.Id) => http.delete(`/contractors/${id}`),
		/** Newest first, from every project of the caller, archived ones too. */
		commissions: (id: T.Id, o?: Sig) =>
			http.get<T.ContractorCommission[]>(`/contractors/${id}/commissions`, o)
	},

	commissions: {
		/** With `includeSubtasks` those of the subtasks follow; `task_id` tells them apart. */
		list: (taskId: T.Id, opts: { includeSubtasks?: boolean } & Sig = {}) =>
			http.get<T.Commission[]>(`/tasks/${taskId}/commissions`, {
				query: { include_subtasks: opts.includeSubtasks || undefined },
				signal: opts.signal
			}),
		create: (taskId: T.Id, data: T.CommissionCreate) =>
			http.post<T.Commission>(`/tasks/${taskId}/commissions`, data),
		update: (id: T.Id, data: T.CommissionUpdate) =>
			http.patch<T.Commission>(`/commissions/${id}`, data),
		remove: (id: T.Id) => http.delete(`/commissions/${id}`),
		pay: (id: T.Id, data: T.PaymentCreate) =>
			http.post<T.Payment>(`/commissions/${id}/payments`, data),
		updatePayment: (paymentId: T.Id, data: T.PaymentUpdate) =>
			http.patch<T.Payment>(`/commission-payments/${paymentId}`, data),
		removePayment: (paymentId: T.Id) => http.delete(`/commission-payments/${paymentId}`),
		overview: (projectId: T.Id, opts: { state?: T.CommissionState[] } & Sig = {}) =>
			http.get<T.CommissionOverview>(`/projects/${projectId}/commissions`, {
				query: { state: opts.state?.length ? opts.state : undefined },
				signal: opts.signal
			})
	},

	wiki: {
		tree: (o?: Sig) => http.get<T.WikiNode[]>('/wiki/tree', o),
		/** Works with earlier paths too: compare the answer's `path`. */
		page: (path: string, opts: { revision?: string } & Sig = {}) =>
			http.get<T.WikiPage>(`/wiki/pages/${wikiPath(path)}`, {
				query: { revision: opts.revision },
				signal: opts.signal
			}),
		create: (data: T.WikiPageCreate) => http.post<T.WikiPage>('/wiki/pages', data),
		/** On a 409 `ApiError.body` is a `WikiConflict`. */
		update: (path: string, data: T.WikiPageUpdate) =>
			http.put<T.WikiSaved>(`/wiki/pages/${wikiPath(path)}`, data),
		/** `beforePath`: a child of the new parent; null puts the page last. */
		move: (path: string, parentPath: string, beforePath: string | null) =>
			http.post<T.WikiPage>(`/wiki/pages/${wikiPath(path)}/move`, {
				parent_path: parentPath,
				before_path: beforePath
			}),
		/** With its subpages. `restore` brings them back. */
		remove: (path: string) => http.delete(`/wiki/pages/${wikiPath(path)}`),
		history: (path: string, opts: { limit?: number; before?: string } & Sig = {}) =>
			http.get<T.WikiPageRevision[]>(`/wiki/pages/${wikiPath(path)}/history`, {
				query: { limit: opts.limit, before: opts.before },
				signal: opts.signal
			}),
		diff: (path: string, opts: { from?: string; to?: string } & Sig = {}) =>
			http.get<T.WikiDiff>(`/wiki/pages/${wikiPath(path)}/diff`, {
				query: { from: opts.from, to: opts.to },
				signal: opts.signal
			}),
		restore: (path: string, revision: string) =>
			http.post<T.WikiPage>(`/wiki/pages/${wikiPath(path)}/restore`, { revision }),
		recent: (opts: { limit?: number; before?: string } & Sig = {}) =>
			http.get<T.WikiRecentChange[]>('/wiki/history', {
				query: { limit: opts.limit, before: opts.before },
				signal: opts.signal
			}),
		search: (q: string, opts: { limit?: number } & Sig = {}) =>
			http.get<T.WikiHit[]>('/wiki/search', {
				query: { q, limit: opts.limit },
				signal: opts.signal
			}),
		mirror: (o?: Sig) => http.get<T.WikiMirror>('/wiki/mirror', o),
		/** Pages in tree order for printing; without a path and with `subtree` the whole wiki. */
		export: (opts: { path?: string; subtree?: boolean } & Sig = {}) =>
			http.get<T.WikiPage[]>('/wiki/export', {
				query: { path: opts.path || undefined, subtree: opts.subtree },
				signal: opts.signal
			}),
		upload: (file: File, o?: Sig) => {
			const form = new FormData();
			form.append('file', file, file.name);
			return http.post<T.WikiMedia>('/wiki/media', form, o);
		}
	},

	notifications: {
		list: (opts: { unread?: boolean; limit?: number } & Sig = {}) =>
			http.get<T.NotificationList>('/notifications', {
				query: { unread: opts.unread, limit: opts.limit },
				signal: opts.signal
			}),
		markRead: (id: T.Id) => http.post<void>(`/notifications/${id}/read`),
		markAllRead: () => http.post<void>('/notifications/read-all')
	},

	/** The AI assistant (D-30). */
	assistant
};

export type Api = typeof api;
