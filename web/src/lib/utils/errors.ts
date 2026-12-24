import { ApiError } from '$lib/api/http';
import { t } from '$lib/i18n/index.svelte';

/**
 * A message a person can read for anything that was thrown. API errors are translated by
 * their code; a `validation` or `conflict` error keeps the server's message, which names the cause.
 */
export function errorMessage(error: unknown): string {
	if (error instanceof ApiError) {
		if ((error.code === 'validation' || error.code === 'conflict') && error.message) {
			const fields = Object.values(error.fields);
			return fields.length ? fields.join(' ') : error.message;
		}
		return t(`error.${error.code}`);
	}
	if (error instanceof Error && error.message) return error.message;
	return t('error.title');
}
