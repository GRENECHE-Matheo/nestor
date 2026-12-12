import BaseAPIService from './api-service';

export const chatProviders = {
	openai: { name: 'GPT · OpenAI', model: 'gpt-5.4-mini', host: 'api.openai.com', keys: 'https://platform.openai.com/api-keys' },
	anthropic: {
		name: 'Claude · Anthropic',
		model: 'claude-haiku-4-5',
		host: 'api.anthropic.com',
		keys: 'https://console.anthropic.com/settings/keys'
	},
	gemini: {
		name: 'Gemini · Google',
		model: 'gemini-3.1-flash-lite',
		host: 'generativelanguage.googleapis.com',
		keys: 'https://aistudio.google.com/apikey'
	},
	mistral: {
		name: 'Mistral AI',
		model: 'mistral-small-latest',
		host: 'api.mistral.ai',
		keys: 'https://console.mistral.ai/api-keys/'
	}
};
export type PersonalMode = keyof typeof chatProviders;
export type ChatMode = 'local' | 'api' | PersonalMode;
export type ConversationTurn = { question: string; reply: string };

class AssistantService extends BaseAPIService {
	options() {
		return this.handleResponse<{ local: boolean; provider?: string; personal?: boolean }>(this.api.get('/assistant/options'));
	}
	models(mode: PersonalMode, personalKey: string, signal: AbortSignal) {
		return this.handleResponse<{ models: string[] }>(
			this.api.post('/assistant/models', { mode, personalKey }, { signal, timeout: 45000 })
		);
	}
	reply(
		mode: ChatMode,
		question: string,
		previous: ConversationTurn[],
		signal: AbortSignal,
		personal?: { personalKey: string; model: string }
	) {
		return this.handleResponse<{ reply: string }>(
			this.api.post('/assistant/chat', { mode, question, previous, ...personal }, { signal, timeout: 45000 })
		);
	}
}
export const assistantService = new AssistantService();
