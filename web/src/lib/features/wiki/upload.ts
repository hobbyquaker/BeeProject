/** Pictures and files for wiki pages, for `<MarkdownEditor upload>`. */
import { api } from '$lib/api';
import type { UploadFn } from '$lib/features/markdown';
import { t } from './messages';
import { mediaMarkdown } from './text';

export const uploadMedia: UploadFn = async (file, signal) => {
	if (file.size === 0) throw new Error(t('edit.emptyFile'));
	return mediaMarkdown(await api.wiki.upload(file, { signal }));
};
