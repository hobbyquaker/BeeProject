/**
 * The HTTP layer of the API client: JSON in and out, the contract's error shape as `ApiError`,
 * and one place that reacts to 401.
 */

export const API_BASE = '/api/v1';

/** The contract's codes plus `network` for a request that never got an answer. */
export type ApiErrorCode =
	| 'bad_request'
	| 'unauthorized'
	| 'forbidden'
	| 'not_found'
	| 'conflict'
	| 'validation'
	| 'one_assignee'
	| 'status_from_subtasks'
	| 'dependency_cycle'
	| 'too_large'
	| 'internal'
	| 'network';

const STATUS_CODES: Record<number, ApiErrorCode> = {
	400: 'bad_request',
	401: 'unauthorized',
	403: 'forbidden',
	404: 'not_found',
	409: 'conflict',
	413: 'too_large',
	422: 'validation'
};

export class ApiError extends Error {
	readonly status: number;
	readonly code: ApiErrorCode;
	/** Field messages of a `validation` error, by field name. */
	readonly fields: Record<string, string>;
	/** The whole JSON answer, for errors that carry more (the wiki's 409 has `current`). */
	readonly body: unknown;

	constructor(
		status: number,
		code: ApiErrorCode,
		message: string,
		fields: Record<string, string> = {},
		body?: unknown
	) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.code = code;
		this.fields = fields;
		this.body = body;
	}

	is(code: ApiErrorCode): boolean {
		return this.code === code;
	}
}

export function isApiError(e: unknown, code?: ApiErrorCode): e is ApiError {
	return e instanceof ApiError && (code === undefined || e.code === code);
}

/** Nobody answered: no connection, or a proxy whose server is away (it restarts). Not a refusal. */
export function isUnreachable(e: unknown): boolean {
	return e instanceof ApiError && (e.code === 'network' || [502, 503, 504].includes(e.status));
}

let ahead = 0;
/** What the server's clock said now, by its last answer: a phone's own clock may be wrong. */
export const serverNow = (): number => Date.now() + ahead;

type UnauthorizedHandler = () => void;

let onUnauthorized: UnauthorizedHandler = () => {
	if (typeof window === 'undefined') return;
	if (window.location.pathname === '/login') return;
	const returnTo = window.location.pathname + window.location.search + window.location.hash;
	window.location.assign('/login?return_to=' + encodeURIComponent(returnTo));
};

/** Replace what happens on a 401 (the app uses a client-side navigation; tests a spy). */
export function setUnauthorizedHandler(fn: UnauthorizedHandler): void {
	onUnauthorized = fn;
}

export type Query = Record<string, string | number | boolean | null | undefined | string[]>;

export interface RequestOptions {
	query?: Query;
	/** A JSON body, or `FormData` for uploads. */
	body?: unknown;
	signal?: AbortSignal;
	/** Do not run the 401 handler (used by the session probe). */
	quiet401?: boolean;
	/** Path is absolute (for `/auth/*`), not under `/api/v1`. */
	absolute?: boolean;
}

export function buildUrl(path: string, query?: Query, absolute = false): string {
	let url = absolute ? path : API_BASE + path;
	if (query) {
		const p = new URLSearchParams();
		for (const [k, v] of Object.entries(query)) {
			if (v === undefined || v === null) continue;
			p.set(k, Array.isArray(v) ? v.join(',') : String(v));
		}
		const s = p.toString();
		if (s) url += '?' + s;
	}
	return url;
}

export async function request<T>(
	method: string,
	path: string,
	opts: RequestOptions = {}
): Promise<T> {
	const headers: Record<string, string> = { Accept: 'application/json' };
	let body: BodyInit | undefined;
	if (opts.body instanceof FormData) {
		body = opts.body;
	} else if (opts.body !== undefined) {
		headers['Content-Type'] = 'application/json';
		body = JSON.stringify(opts.body);
	}

	let res: Response;
	try {
		res = await fetch(buildUrl(path, opts.query, opts.absolute), {
			method,
			headers,
			body,
			signal: opts.signal,
			credentials: 'same-origin'
		});
	} catch (e) {
		if (e instanceof DOMException && e.name === 'AbortError') throw e;
		throw new ApiError(0, 'network', e instanceof Error ? e.message : 'network error');
	}

	const date = Date.parse(res.headers.get('Date') ?? '');
	if (!Number.isNaN(date)) ahead = date - Date.now();

	if (res.ok) {
		if (res.status === 204) return undefined as T;
		const text = await res.text();
		return (text ? JSON.parse(text) : undefined) as T;
	}

	let code: ApiErrorCode = STATUS_CODES[res.status] ?? 'internal';
	let message = res.statusText || `HTTP ${res.status}`;
	let fields: Record<string, string> = {};
	let answer: unknown;
	try {
		answer = await res.json();
		const data = answer as {
			error?: { code?: ApiErrorCode; message?: string; fields?: Record<string, string> };
		};
		if (data?.error) {
			code = data.error.code ?? code;
			message = data.error.message ?? message;
			fields = data.error.fields ?? {};
		}
	} catch {
		// not JSON (a proxy's error page): keep the status-derived values
	}
	if (res.status === 401 && !opts.quiet401) onUnauthorized();
	throw new ApiError(res.status, code, message, fields, answer);
}

export const http = {
	get: <T>(path: string, opts?: RequestOptions) => request<T>('GET', path, opts),
	post: <T>(path: string, body?: unknown, opts?: RequestOptions) =>
		request<T>('POST', path, { ...opts, body }),
	put: <T>(path: string, body?: unknown, opts?: RequestOptions) =>
		request<T>('PUT', path, { ...opts, body }),
	patch: <T>(path: string, body?: unknown, opts?: RequestOptions) =>
		request<T>('PATCH', path, { ...opts, body }),
	delete: <T = void>(path: string, opts?: RequestOptions) => request<T>('DELETE', path, opts)
};
