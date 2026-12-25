/**
 * Types of the backend contract (docs/api.md). Keep in step with that file.
 * JSON is snake_case and the types keep it, so no mapping layer is needed.
 */

import type { AssistantStatus } from './assistant';

export type Id = number;
/** RFC 3339 UTC timestamp. */
export type Timestamp = string;
/** `YYYY-MM-DD`. */
export type DateString = string;

export type Role = 'owner' | 'member' | 'viewer';
export type Priority = 'urgent' | 'high' | 'medium' | 'low';
export type StatusCategory = 'backlog' | 'ready' | 'active' | 'done';

/** How often a task can come back. */
export const REPEATS = ['week', '2_weeks', 'month', '3_months', '6_months', 'year'] as const;
export type Repeat = (typeof REPEATS)[number];
export const PRIORITIES: readonly Priority[] = ['urgent', 'high', 'medium', 'low'];
export const STATUS_CATEGORIES: readonly StatusCategory[] = ['backlog', 'ready', 'active', 'done'];
export const ROLES: readonly Role[] = ['owner', 'member', 'viewer'];

export interface User {
	id: Id;
	name: string;
	email: string;
	avatar_url: string | null;
	/** Only on `/me`: may set up what holds for the whole instance (the assistant). */
	admin?: boolean;
}

export interface Project {
	id: Id;
	key: string;
	name: string;
	description: string;
	role: Role;
	archived: boolean;
	currency: string;
	/** The day it is all for: the wedding, the move. */
	target_date: DateString | null;
	created_at: Timestamp;
	open_task_count: number;
	/** By name. Part of every `Project`, also in the list. */
	members: Member[];
	/** The caller watches every task of the project, new ones too (D-29). */
	watching: boolean;
	/** `false`: one person per task (D-39). Tasks that had several before keep them. */
	multiple_assignees: boolean;
	/** Open tasks and subtasks with several assignees. */
	shared_task_count: number;
	/** A key of the palette; `null` when none was chosen. */
	color: string | null;
}

/** The installation, for admins; all of it is set on the server. */
export interface Instance {
	version: string;
	base_url: string;
	/** Host of the identity provider; '' without one. */
	sign_in: string;
	/** Everybody may sign in as anybody: for development only. */
	dev_auth: boolean;
	admins: string[];
	users: number;
	/** Archived ones included. */
	projects: number;
	max_upload_mb: number;
	default_locale: string;
	default_timezone: string;
	wiki_mirror: boolean;
	mail: {
		available: boolean;
		/** `host:port`; '' without a mail server, like `from`. */
		server: string;
		from: string;
		waiting: number;
		/** Given up since the last one that went out. */
		failed: number;
		last_sent_at: Timestamp | null;
		/** Why the newest of those waiting or given up did not go out. */
		last_error: string | null;
	};
}

export interface Member {
	user: User;
	role: Role;
}

export interface Status {
	id: Id;
	project_id: Id;
	name: string;
	category: StatusCategory;
	position: number;
	color: string;
}

export interface Label {
	id: Id;
	project_id: Id;
	name: string;
	color: string;
}

export interface ProjectDetail extends Project {
	statuses: Status[];
	labels: Label[];
}

export interface TaskSummary {
	id: Id;
	ref: string;
	project_id: Id;
	number: number;
	parent_id: Id | null;
	title: string;
	status_id: Id;
	status_category: StatusCategory;
	priority: Priority;
	/** Who does it, in the order they were assigned; empty for nobody. */
	assignees: User[];
	/** Its own labels, the ones that can be changed on it. */
	label_ids: Id[];
	/** The labels of the task a subtask belongs to, which hold for it too (`allLabelIds`); they may be among its own as well. */
	inherited_label_ids: Id[];
	/** The plan: when one intends to start. Editable. */
	planned_start_date: DateString | null;
	due_date: DateString | null;
	/** When it is done, the next one is made and carries this on; `null`: never. Not for subtasks. */
	repeat: Repeat | null;
	/** The task that was made when this one was done. */
	repeat_next: RepeatNext | null;
	/** Read-only: set by the server when the task enters an `active` status. */
	started_at: Timestamp | null;
	position: number;
	/** Without the subtasks that are not needed, which `subtask_not_needed_count` counts. */
	subtask_count: number;
	subtask_done_count: number;
	subtask_not_needed_count: number;
	/** The tick boxes in the description, without those in code and quoted text; and the ticked ones. */
	checklist_count: number;
	checklist_done_count: number;
	/** Waits for a task (`open_blocker_ids`) or for a decision (`waiting_decisions`). */
	blocked: boolean;
	/** The open decisions it depends on, as a whole or on an option (its own, not those of its parent). */
	waiting_decisions: DecisionRef[];
	/** Another option was chosen than the one it depends on (D-46). It waits for nothing then. */
	not_needed: NotNeeded | null;
	/** The blockers that are not done and needed, also those in projects the caller cannot see. */
	open_blocker_ids: Id[];
	blocked_by_count: number;
	blocks_count: number;
	comment_count: number;
	attachment_count: number;
	open_decision_count: number;
	commission_open_count: number;
	shopping_open_count: number;
	shopping_open_cents: number;
	/** Who is on it or will come: the ordered commission with the next appointment. */
	commissioned: CommissionedSummary | null;
	created_at: Timestamp;
	updated_at: Timestamp;
	completed_at: Timestamp | null;
}

export interface RepeatNext {
	id: Id;
	ref: string;
	planned_start_date: DateString | null;
	due_date: DateString | null;
}

/** A decision as the summary of another task names it. */
export interface DecisionRef {
	id: Id;
	/** The task the decision is on, and its ref. */
	task_id: Id;
	ref: string;
	/** `null` when that task is in another project: not everybody who reads the summary may see it. */
	question: string | null;
}

/** Why a task is not needed. */
export interface NotNeeded extends DecisionRef {
	/** What was chosen; `null` like the question. */
	chosen: string | null;
}

/** A decision a task waits for, whatever is chosen. */
export interface DecisionDependency {
	decision_id: Id;
	state: DecisionState;
	/** `null` (and no options) when the caller cannot see the decision; `chosen` also while it is open. */
	question: string | null;
	chosen: string | null;
	options: { id: Id; title: string }[];
	/** The task the decision is on: it can be the waiting task itself. */
	task: TaskLink;
}

/** An option of a decision a task depends on. */
export interface OptionDependency {
	option_id: Id;
	decision_id: Id;
	state: 'open' | 'chosen' | 'not_chosen';
	/** These three are `null` when the caller cannot see the decision; `chosen` also while it is open. */
	option: string | null;
	question: string | null;
	chosen: string | null;
	/** The task the decision is on. */
	task: TaskLink;
}

/** What a task's summary tells about a commission in state `commissioned`. */
export interface CommissionedSummary {
	title: string;
	/** The name; `null` when nobody was entered. */
	contractor: string | null;
	appointment_start: DateString | null;
	appointment_end: DateString | null;
	/** `HH:MM`, on the first day; `null`: whole days. No time zone. */
	appointment_start_time: string | null;
	/** `HH:MM`, on the last day; only with a start time. */
	appointment_end_time: string | null;
}

/** A task in a project the caller cannot see: only its id and ref are known. */
export interface RestrictedTask {
	id: Id;
	ref: string;
	restricted: true;
}

export type TaskLink = TaskSummary | RestrictedTask;

export function isRestricted(t: TaskLink): t is RestrictedTask {
	return (t as RestrictedTask).restricted === true;
}

export interface Task extends TaskSummary {
	description: string;
	created_by: User;
	parent: TaskSummary | null;
	subtasks: TaskSummary[];
	blocked_by: TaskLink[];
	blocks: TaskLink[];
	depends_on_options: OptionDependency[];
	depends_on_decisions: DecisionDependency[];
	attachments: Attachment[];
	/** Whether the caller watches the task, and why; everybody who does (D-29). */
	watching: boolean;
	watch_reason: WatchReason | null;
	watchers: User[];
}

/** Why somebody watches a task: they chose to, were involved, or watch the whole project. */
export type WatchReason = 'manual' | 'created' | 'assigned' | 'commented' | 'mentioned' | 'project';

export interface WatchState {
	watching: boolean;
	reason?: WatchReason | null;
}

export interface Comment {
	id: Id;
	task_id: Id;
	author: User;
	body: string;
	created_at: Timestamp;
	updated_at: Timestamp;
	edited: boolean;
}

export type ActivityKind =
	| 'task_created'
	| 'title_changed'
	| 'description_changed'
	| 'status_changed'
	| 'priority_changed'
	| 'assignee_changed'
	| 'planned_start_changed'
	| 'due_date_changed'
	| 'repeat_changed'
	| 'label_added'
	| 'label_removed'
	| 'parent_changed'
	| 'dependency_added'
	| 'dependency_removed'
	| 'option_dependency_added'
	| 'option_dependency_removed'
	| 'decision_dependency_added'
	| 'decision_dependency_removed'
	| 'subtask_added'
	| 'attachment_added'
	| 'attachment_removed'
	| 'comment_added'
	| 'shopping_item_added'
	| 'shopping_item_changed'
	| 'shopping_item_removed'
	| 'decision_added'
	| 'decision_decided'
	| 'decision_reopened'
	| 'decision_removed'
	| 'commission_added'
	| 'commission_changed'
	| 'commission_moved'
	| 'commission_removed';

export interface ActivityData {
	/** Lists of names for `assignee_changed`. */
	from?: string | string[] | null;
	to?: string | string[] | null;
	name?: string;
	question?: string;
	/** `status_changed`: the status followed the subtasks. */
	automatic?: boolean;
	changes?: { field: string; from: string | null; to: string | null }[];
	[key: string]: unknown;
}

export interface Activity {
	id: Id;
	task_id: Id;
	actor: User;
	kind: ActivityKind;
	/**
	 * Human-readable values (names, refs) that render without lookups: mostly `from` / `to`,
	 * per kind also `name`, `question` or `changes` (see *Objects* in docs/api.md).
	 */
	data: ActivityData;
	created_at: Timestamp;
}

export interface Attachment {
	id: Id;
	task_id: Id | null;
	filename: string;
	content_type: string;
	size: number;
	url: string;
	is_image: boolean;
	uploader: User;
	created_at: Timestamp;
}

export type ShoppingState = 'open' | 'ordered' | 'bought';
export const SHOPPING_STATES: readonly ShoppingState[] = ['open', 'ordered', 'bought'];

export interface ShoppingItem {
	id: Id;
	task_id: Id;
	name: string;
	url: string | null;
	vendor: string | null;
	quantity: number;
	unit_price_cents: number | null;
	total_cents: number | null;
	state: ShoppingState;
	note: string | null;
	position: number;
	created_by: User;
	created_at: Timestamp;
	updated_at: Timestamp;
	bought_at: Timestamp | null;
}

export interface ShoppingGroup {
	task: TaskSummary;
	parent: TaskSummary | null;
	effective_priority: Priority;
	/** The task is actionable or in progress per the todo rules. */
	next: boolean;
	items: ShoppingItem[];
	open_cents: number;
}

export interface ShoppingOverview {
	currency: string;
	totals: {
		open_cents: number;
		ordered_cents: number;
		bought_cents: number;
		open_unpriced_count: number;
		next_cents: number;
	};
	groups: ShoppingGroup[];
}

export type DecisionState = 'open' | 'decided';

export interface DecisionOption {
	id: Id;
	title: string;
	description: string | null;
	/** What the option costs, in the project's currency. `null`: not known, which is not "free". */
	price_cents: number | null;
	position: number;
	/** The tasks that are only needed if this option is chosen. */
	tasks: TaskLink[];
}

export interface Decision {
	id: Id;
	task_id: Id;
	question: string;
	context: string | null;
	state: DecisionState;
	options: DecisionOption[];
	chosen_option_id: Id | null;
	rationale: string | null;
	decided_by: User | null;
	decided_at: Timestamp | null;
	created_by: User;
	created_at: Timestamp;
	updated_at: Timestamp;
	/** Those that wait until it is taken, whatever is chosen. */
	tasks: TaskLink[];
}

export interface ProjectDecision {
	decision: Decision;
	task: TaskSummary;
	effective_priority: Priority;
}

/**
 * Anyone hired or booked: a tradesperson, a caterer, a venue, a band; shared by the whole
 * instance. The UI calls them "Dienstleister" / "Service providers" (D-20).
 */
export interface Contractor {
	id: Id;
	name: string;
	/** Free text: the kind of service (electrician, caterer, venue …). */
	trade: string | null;
	contact_person: string | null;
	phone: string | null;
	email: string | null;
	website: string | null;
	address: string | null;
	note: string | null;
	created_at: Timestamp;
}

export type CommissionState =
	'planned' | 'requested' | 'quoted' | 'commissioned' | 'done' | 'rejected';
export const COMMISSION_STATES: readonly CommissionState[] = [
	'planned',
	'requested',
	'quoted',
	'commissioned',
	'done',
	'rejected'
];

/** Money paid for a commission: a deposit, a part or all of it. */
export interface Payment {
	id: Id;
	/** 0 says "settled" while the price is not known. */
	amount_cents: number;
	date: DateString;
	note: string | null;
	created_at: Timestamp;
}

export interface Commission {
	id: Id;
	task_id: Id;
	/** `null` while nobody is found yet. */
	contractor: Contractor | null;
	/** Mostly empty: it is about getting its task done. Tells different jobs on one task apart. */
	title: string;
	state: CommissionState;
	/** When it was created or its state last changed. */
	state_since: Timestamp;
	/** Requested, and no answer for so long that it is time to ask again. */
	quote_overdue: boolean;
	quote_cents: number | null;
	final_cents: number | null;
	/** By date. */
	payments: Payment[];
	/** The sum of the payments. */
	paid_cents: number;
	/** Still to be paid: 0 unless commissioned or done, `null` while the price is not known. */
	open_cents: number | null;
	/** Commissioned or done, and the payments cover the price. */
	paid: boolean;
	/** Only in the answer to `paid: true`: the payment that was added for it. */
	added_payment_id?: Id;
	appointment_start: DateString | null;
	appointment_end: DateString | null;
	/** `HH:MM`, on the first day; `null`: whole days. No time zone. */
	appointment_start_time: string | null;
	/** `HH:MM`, on the last day; only with a start time. */
	appointment_end_time: string | null;
	note: string | null;
	position: number;
	created_by: User;
	created_at: Timestamp;
	updated_at: Timestamp;
}

export type CommissionAction =
	| 'find'
	| 'wait_for_quote'
	| 'decide'
	| 'wait_for_appointment'
	| 'confirm_done'
	| 'pay'
	/** Only on a task that is done: an open quote, and a booking that was only planned. */
	| 'turn_down'
	| 'drop';

export interface CommissionOverview {
	currency: string;
	totals: {
		quoted_cents: number;
		commissioned_cents: number;
		done_unpaid_cents: number;
		paid_cents: number;
	};
	next_actions: {
		action: CommissionAction;
		commission: Commission;
		task: TaskSummary;
		effective_priority: Priority;
	}[];
	appointments: { commission: Commission; task: TaskSummary }[];
	groups: { task: TaskSummary; parent: TaskSummary | null; commissions: Commission[] }[];
}

/** Where a contractor was commissioned before; amounts are in the currency of the task's project. */
export interface ContractorCommission {
	commission: Commission;
	task: TaskSummary;
}

/** The project's money at a glance, from shopping lists and commissions. */
export interface ProjectCosts {
	currency: string;
	materials: { open_cents: number; ordered_cents: number; bought_cents: number };
	contractors: {
		quoted_cents: number;
		commissioned_cents: number;
		done_unpaid_cents: number;
		paid_cents: number;
	};
	/** bought + paid */
	spent_cents: number;
	/** ordered + commissioned + done unpaid */
	committed_cents: number;
	/** open + quoted */
	planned_cents: number;
}

export type NotificationKind = 'assigned' | 'commented' | 'unblocked' | 'mentioned' | 'changed';
export const NOTIFICATION_KINDS: readonly NotificationKind[] = [
	'assigned',
	'mentioned',
	'commented',
	'unblocked',
	'changed'
];

export interface Notification {
	id: Id;
	kind: NotificationKind;
	task: TaskSummary;
	actor: User | null;
	/** The entry of the task's history it is about; always there for `changed`. */
	activity?: Pick<Activity, 'kind' | 'data'> | null;
	read: boolean;
	created_at: Timestamp;
}

export type DigestInterval = 'off' | 'daily' | 'weekly';
export const EMAIL_DELAYS = [0, 15, 60, 240] as const;

/** The signed-in user's own settings (D-29). */
export interface UserSettings {
	/** Language of the e-mails. */
	locale: 'de' | 'en';
	/** IANA name. */
	timezone: string;
	/** False while language or time zone are the server's defaults: tell it the browser's. */
	initialized: boolean;
	email: string;
	email_enabled: boolean;
	email_kinds: Record<NotificationKind, boolean>;
	/** How long notifications are collected for one mail. */
	email_delay_minutes: number;
	digest: DigestInterval;
	/** `HH:MM` in `timezone`. */
	digest_time: string;
	/** 1 = Monday … 7 = Sunday; for `weekly`. */
	digest_weekday: number;
	/** Which kinds go to the devices with notifications. */
	push_kinds: Record<NotificationKind, boolean>;
	/** False when the server cannot send e-mail. */
	mail_available: boolean;
}

/** The calendar subscription (item 99): what it shows. The link itself is told only once. */
export interface CalendarFeed {
	/** Also tasks that others have; without it one's own and those of nobody. */
	all_tasks: boolean;
	/** With service providers. */
	appointments: boolean;
	/** Of the projects. */
	target_dates: boolean;
	/** Of the link. */
	created_at: Timestamp;
	/** When a calendar last fetched it (to about ten minutes), null: never. */
	last_used_at: Timestamp | null;
}
export type CalendarFeedUpdate = Partial<
	Pick<CalendarFeed, 'all_tasks' | 'appointments' | 'target_dates'>
>;
export interface CalendarAnswer {
	/** Null: there is no link. */
	feed: CalendarFeed | null;
	/** Only in the answer that made the link: the server does not know it afterwards. */
	url?: string;
}

/** A browser or installed app in which the person has switched notifications on. */
export interface PushDevice {
	id: Id;
	name: string;
	created_at: Timestamp;
	/** When the app was last opened there. */
	seen_at: Timestamp;
}

export interface PushInfo {
	/** The key browsers subscribe with, base64url. */
	public_key: string;
	devices: PushDevice[];
}

/** A `PushSubscription` as its `toJSON()` gives it, with a name for the list. */
export interface PushDeviceCreate {
	endpoint: string;
	keys: { p256dh: string; auth: string };
	name: string;
}

/** The summary as it would be sent now. */
export interface SummaryPreview {
	/** Nothing to report: no mail would be sent. */
	empty: boolean;
	subject: string;
	text: string;
	html: string;
}

export type UserSettingsUpdate = Partial<
	Omit<UserSettings, 'email' | 'mail_available' | 'email_kinds' | 'push_kinds' | 'initialized'>
> & {
	email_kinds?: Partial<Record<NotificationKind, boolean>>;
	push_kinds?: Partial<Record<NotificationKind, boolean>>;
};

export interface NotificationList {
	items: Notification[];
	unread_count: number;
}

export interface TodoNext {
	task: TaskSummary;
	effective_priority: Priority;
	/** The task whose priority was inherited, if higher than the own one. */
	boosted_by: TaskLink | null;
	unblocks_count: number;
	parent: TaskSummary | null;
	/** What the user has to do about a booking of the task, `null` for nothing. */
	commission_action: { action: CommissionAction; commission: Commission } | null;
}

/** The task waits for somebody else: who is booked for it, or who was asked for a quote. */
export interface TodoWaiting {
	task: TaskSummary;
	effective_priority: Priority;
	unblocks_count: number;
	parent: TaskSummary | null;
	/** The booking it waits for, the one of `task.commissioned`; with nobody booked the quote requested first. */
	commission: Commission;
	/** How many requested quotes it waits for. */
	requested_count: number;
}

export interface TodoBlocked {
	task: TaskSummary;
	effective_priority: Priority;
	waiting_for: TaskLink[];
	/** Its own and those of its parent. `question` is only `null` where the caller cannot see it. */
	waiting_decisions: DecisionRef[];
	parent: TaskSummary | null;
}

/** An open decision that tasks of the list wait for. */
export interface TodoDecision {
	decision: Decision;
	task: TaskSummary;
	parent: TaskSummary | null;
	/** That of the most important task that waits. */
	effective_priority: Priority;
	waiting_count: number;
}

export interface Todo {
	/** The one that holds up the most important task first. */
	decisions: TodoDecision[];
	next: TodoNext[];
	/** By appointment, those without one after them, then those that only wait for quotes. */
	waiting_for_provider: TodoWaiting[];
	blocked: TodoBlocked[];
}

/** `from` blocks `to`. */
export interface DependencyEdge {
	from: Id;
	to: Id;
}

export interface Graph {
	nodes: TaskLink[];
	edges: DependencyEdge[];
	decisions: GraphDecision[];
}

/** A decision in the graph, with what hangs on each of its options. */
export interface GraphDecision {
	id: Id;
	/** `null`, like the titles, where the caller cannot see the task it is on. */
	question: string | null;
	state: DecisionState;
	task: TaskLink;
	parent: TaskLink | null;
	/** All of them, also those nobody depends on. */
	options: GraphOption[];
	/** Those that wait for it, whatever is chosen. */
	task_ids: Id[];
}
export interface GraphOption {
	id: Id;
	title: string | null;
	chosen: boolean;
	task_ids: Id[];
}

export interface Timeline {
	tasks: TaskSummary[];
	edges: DependencyEdge[];
}

export interface AuthConfig {
	dev_auth: boolean;
	oidc: boolean;
	/** The people of the demo data, to sign in as with one click; only with the dev login. */
	demo_users?: { name: string; email: string }[];
	/** Where the source of this version is (`BEE_SOURCE_URL`); absent when not configured. */
	source_url?: string;
}

// ── request payloads ────────────────────────────────────────────────────────

export interface ProjectCreate {
	key: string;
	name: string;
	description?: string;
	currency?: string;
	target_date?: DateString | null;
	/** Language of the default columns' names; English if absent. */
	locale?: 'de' | 'en';
}
export interface ProjectDuplicate {
	key: string;
	name: string;
	/** What comes along; all of it when absent. Decisions and shopping lists need the tasks. */
	tasks?: boolean;
	decisions?: boolean;
	shopping?: boolean;
	members?: boolean;
	/** Moves the dates along with the target date; without it the copy has none. */
	target_date?: DateString | null;
}
export interface ProjectUpdate {
	name?: string;
	description?: string;
	archived?: boolean;
	currency?: string;
	target_date?: DateString | null;
	multiple_assignees?: boolean;
	color?: string | null;
}
export interface StatusCreate {
	name: string;
	category: StatusCategory;
	color?: string;
}
export type StatusUpdate = Partial<StatusCreate>;
export interface LabelCreate {
	name: string;
	color: string;
}
export type LabelUpdate = Partial<LabelCreate>;

export interface TaskCreate {
	title: string;
	description?: string;
	status_id?: Id;
	priority?: Priority;
	/** The whole list, in order. */
	assignee_ids?: Id[];
	planned_start_date?: DateString | null;
	due_date?: DateString | null;
	repeat?: Repeat | null;
	label_ids?: Id[];
	parent_id?: Id | null;
	/** The task of the same column (or parent) it goes in front of; else it goes to the end. */
	before_task_id?: Id | null;
}
/** Partial: only present keys change, `null` clears. */
export type TaskUpdate = Partial<Omit<TaskCreate, 'before_task_id'>>;

export interface TaskMove {
	/** Optional only for subtasks (ordering inside the parent). */
	status_id?: Id;
	before_task_id: Id | null;
}

/** A deleted task in the project's trash. */
export interface TrashedTask {
	task_id: Id;
	project_id: Id;
	ref: string;
	title: string;
	/** Of a subtask that was deleted alone. */
	parent_title: string | null;
	subtask_count: number;
	deleted_by: User | null;
	deleted_at: string;
	/** When it goes for good. */
	expires_at: string;
}

export interface ShoppingItemCreate {
	name: string;
	url?: string | null;
	vendor?: string | null;
	quantity?: number;
	unit_price_cents?: number | null;
	note?: string | null;
	state?: ShoppingState;
}
export type ShoppingItemUpdate = Partial<ShoppingItemCreate>;

export interface DecisionOptionInput {
	title: string;
	description?: string | null;
	price_cents?: number | null;
}
export interface DecisionCreate {
	question: string;
	context?: string | null;
	options?: DecisionOptionInput[];
	/** The task waits for it from the start. */
	task_waits?: boolean;
}
export interface DecisionUpdate {
	question?: string;
	context?: string | null;
}

export interface ContractorCreate {
	name: string;
	trade?: string | null;
	contact_person?: string | null;
	phone?: string | null;
	email?: string | null;
	website?: string | null;
	address?: string | null;
	note?: string | null;
}
export type ContractorUpdate = Partial<ContractorCreate>;

export interface CommissionCreate {
	/** Without one it stands for its task. */
	title?: string | null;
	contractor_id?: Id | null;
	state?: CommissionState;
	quote_cents?: number | null;
	final_cents?: number | null;
	paid?: boolean;
	appointment_start?: DateString | null;
	appointment_end?: DateString | null;
	appointment_start_time?: string | null;
	appointment_end_time?: string | null;
	note?: string | null;
}
export type CommissionUpdate = Partial<CommissionCreate> & {
	/** Moves it to another task of the same project. */
	task_id?: Id;
};

export interface PaymentCreate {
	amount_cents: number;
	/** Today by default. */
	date?: DateString;
	note?: string | null;
}
export type PaymentUpdate = Partial<PaymentCreate>;

// ── wiki ────────────────────────────────────────────────────────────────────

/** A page in the tree. `path` is its slug path ("haus/heizung") and changes with the title. */
export interface WikiNode {
	path: string;
	title: string;
	children: WikiNode[];
	updated_at: Timestamp;
}
export interface WikiPageRef {
	path: string;
	title: string;
}
export interface WikiPage extends WikiPageRef {
	/** Markdown without the title. */
	body: string;
	/** The last change of this page: the `base_revision` of an edit that starts from here. */
	revision: string;
	updated_at: Timestamp;
	updated_by: User | null;
	breadcrumbs: WikiPageRef[];
	backlinks: WikiPageRef[];
}
/** The answer to a save: `merged` when it contains changes others made meanwhile. */
export interface WikiSaved extends WikiPage {
	merged: boolean;
}
/** The body of the 409 to a save (`ApiError.body`); `current` is null when the page was deleted. */
export interface WikiConflict {
	current: WikiPage | null;
}
export type WikiChange = 'added' | 'changed' | 'moved' | 'deleted';
export interface WikiRevision {
	revision: string;
	message: string;
	/** The message was generated, in English: show a text made from `change` and `title` instead. */
	automatic: boolean;
	author: User | null;
	author_name: string;
	created_at: Timestamp;
}
export interface WikiPageRevision extends WikiRevision {
	path: string;
	title: string;
	change: WikiChange;
}
export interface WikiDiff {
	from: WikiRevision | null;
	to: WikiRevision;
	old_title: string;
	new_title: string;
	old: string;
	new: string;
}
export interface WikiRecentChange {
	revision: WikiRevision;
	pages: (WikiPageRef & { old_path: string | null; change: WikiChange })[];
}
export interface WikiHit extends WikiPageRef {
	/** Plain text; matches are between U+0002 and U+0003. */
	snippet: string;
}
export interface WikiMedia {
	url: string;
	filename: string;
	content_type: string;
	size: number;
	is_image: boolean;
}
export interface WikiMirror {
	enabled: boolean;
	remote: string | null;
	last_push_at: Timestamp | null;
	last_error: string | null;
	pending: boolean;
}
export interface WikiPageCreate {
	/** "" for the top level. */
	parent_path: string;
	title: string;
	body?: string;
}
export interface WikiPageUpdate {
	title?: string;
	body?: string;
	base_revision: string;
	message?: string;
}

// ── live events (SSE) ───────────────────────────────────────────────────────

interface EventBase {
	project_id: Id;
	actor_id: Id | null;
}

export interface LiveEvents {
	'task.created': EventBase & { task: TaskSummary };
	'task.updated': EventBase & { task: TaskSummary };
	'task.deleted': EventBase & { task_id: Id; parent_id: Id | null };
	'task.detail_changed': EventBase & { task_id: Id };
	/** Something came into the project's trash or left it. */
	'trash.changed': EventBase;
	'project.updated': EventBase;
	'project.deleted': EventBase;
	'notification.created': Partial<EventBase> & { notification: Notification };
	/** Read in one of the person's own sessions, perhaps this one. */
	'notification.read': { actor_id: Id; ids: Id[] };
	/** A user changed their picture; goes to everybody. */
	'user.updated': { actor_id: Id; user: User };
	'wiki.updated': {
		path: string;
		old_path: string | null;
		revision: string;
		deleted: boolean;
		actor_id: Id | null;
	};
	'wiki.tree_changed': { actor_id: Id | null };
	/** An admin changed whether the assistant is there, or what it may do; goes to everybody. */
	'assistant.status': AssistantStatus;
}

export type LiveEventType = keyof LiveEvents;

export const LIVE_EVENT_TYPES: readonly LiveEventType[] = [
	'task.created',
	'task.updated',
	'task.deleted',
	'task.detail_changed',
	'trash.changed',
	'project.updated',
	'project.deleted',
	'notification.created',
	'notification.read',
	'user.updated',
	'wiki.updated',
	'wiki.tree_changed',
	'assistant.status'
];
