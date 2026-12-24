/**
 * The upload function hosts pass to `<MarkdownEditor upload={…}>`.
 *
 *   const upload = createUploader(projectId, taskId);   // attached to the task; any file
 *   const upload = createUploader(projectId);           // no task yet, or a comment: images only
 */
import { api, isApiError, type Id } from '$lib/api';
import { t } from './messages';

/** Uploads a file and returns the markdown that shows it. Throws an error with a readable message. */
export type UploadFn = (file: File, signal?: AbortSignal) => Promise<string>;

export function createUploader(projectId: Id, taskId?: Id | null): UploadFn {
	return async (file, signal) => {
		if (file.size === 0) throw new Error(t('error.empty'));
		try {
			const a = await api.attachments.upload(projectId, file, taskId ?? undefined, { signal });
			return api.attachments.markdown(a);
		} catch (e) {
			// The server's sentence is English and technical; here there is only one reason for a 422.
			if (!taskId && isApiError(e, 'validation'))
				throw new Error(t('error.notAnImage'), { cause: e });
			throw e;
		}
	};
}
