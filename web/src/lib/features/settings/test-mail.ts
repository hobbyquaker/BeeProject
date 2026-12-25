/** Sends oneself a message through the server's mail, and says in words how it went. */
import { api, isApiError } from '$lib/api';
import { errorMessage } from '$lib/utils/errors';
import { t } from './messages';

export interface TestMailResult {
	ok: boolean;
	text: string;
}

export async function sendTestMail(email: string): Promise<TestMailResult> {
	try {
		await api.settings.testMail();
		return { ok: true, text: t('mail.testSent', { email }) };
	} catch (e) {
		const status = isApiError(e) ? e.status : 0;
		if (status === 429) return { ok: false, text: t('mail.testSoon') };
		const why = status === 502 ? t('mail.testServer') : errorMessage(e);
		return { ok: false, text: `${t('mail.testFailed')} ${why}` };
	}
}
