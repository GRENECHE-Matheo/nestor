import BaseAPIService from './api-service';

export type ChatMode = 'local' | 'api' | 'mistral';
export type ConversationTurn = { question: string; reply: string };

class AssistantService extends BaseAPIService {
	options() {
		return this.handleResponse<{ local: boolean; provider?: string; mistral?: boolean }>(this.api.get('/assistant/options'));
	}

	reply(mode: ChatMode, question: string, previous: ConversationTurn[], signal: AbortSignal, mistralKey?: string) {
		return this.handleResponse<{ reply: string }>(
			this.api.post(
				'/assistant/chat',
				{ mode, question, previous, mistralKey: mode === 'mistral' ? mistralKey : undefined },
				{ signal, timeout: 45000 }
			)
		);
	}
}
export const assistantService = new AssistantService();
