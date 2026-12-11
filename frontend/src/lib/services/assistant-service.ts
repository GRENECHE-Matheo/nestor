import BaseAPIService from './api-service';

export type ChatMode = 'local' | 'api';
export type ConversationTurn = { question: string; reply: string };

class AssistantService extends BaseAPIService {
	options() {
		return this.handleResponse<{ local: boolean; provider?: string }>(this.api.get('/assistant/options'));
	}

	reply(mode: ChatMode, question: string, previous: ConversationTurn[], signal: AbortSignal) {
		return this.handleResponse<{ reply: string }>(
			this.api.post('/assistant/chat', { mode, question, previous }, { signal, timeout: 45000 })
		);
	}
}
export const assistantService = new AssistantService();
