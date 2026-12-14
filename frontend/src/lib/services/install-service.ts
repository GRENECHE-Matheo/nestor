import type { ForgeRepo, ForgeSetup, ForgeStatus, InstallContext, InstallJob, InstallPlan } from '#lib/types/install.js';

import BaseAPIService from './api-service';

// One-click install of a catalogue app: Nestor fills its settings, asks the rest, then makes and starts its project.
class InstallService extends BaseAPIService {
	async forge(page: number): Promise<ForgeStatus> {
		return this.handleResponse(this.api.get('/install/forge', { params: { page } }));
	}
	async installForge(input: ForgeSetup): Promise<InstallJob> {
		return this.handleResponse(this.api.post('/install/forge', input));
	}
	async createHostedRepo(name: string, visible: boolean): Promise<ForgeRepo> {
		return this.handleResponse(this.api.post('/install/forge/repositories', { name, public: visible }));
	}
	async plan(templateId: string, context: InstallContext): Promise<InstallPlan> {
		return this.handleResponse(this.api.post(`/install/templates/${encodeURIComponent(templateId)}/plan`, context));
	}

	/** Starts the install; it goes on in the background, as pulling the app can take minutes. */
	async install(templateId: string, context: InstallContext, answers: Record<string, string>): Promise<InstallJob> {
		return this.handleResponse(this.api.post(`/install/templates/${encodeURIComponent(templateId)}`, { ...context, answers }));
	}

	async job(id: string): Promise<InstallJob> {
		return this.handleResponse(this.api.get(`/install/jobs/${encodeURIComponent(id)}`));
	}
}

export const installService = new InstallService();
