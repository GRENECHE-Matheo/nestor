import type {
	AdGuardState,
	ForgeRepo,
	ForgeSetup,
	ForgeStatus,
	InstallContext,
	InstallJob,
	InstallPlan,
	OriginChange,
	ProjectOrigin,
	RepositoryPlan,
	SitePlan
} from '#lib/types/install.js';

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
	async install(
		templateId: string,
		context: InstallContext,
		answers: Record<string, string>,
		ports: Record<string, number>,
		anotherCopy = false
	): Promise<InstallJob> {
		return this.handleResponse(
			this.api.post(`/install/templates/${encodeURIComponent(templateId)}`, { ...context, answers, ports, anotherCopy })
		);
	}

	/** Reads a Git repository; `file` picks one when several can start an app. */
	async planRepository(address: string, context: InstallContext, file?: string): Promise<RepositoryPlan> {
		return this.handleResponse(this.api.post('/install/repositories/plan', { ...context, address, file }));
	}

	async installRepository(
		address: string,
		plan: RepositoryPlan,
		context: InstallContext,
		answers: Record<string, string>,
		ports: Record<string, number>,
		anotherCopy: boolean
	): Promise<InstallJob> {
		const { branch, file, commit } = plan.repository;
		return this.handleResponse(
			this.api.post('/install/repositories', {
				...context,
				address,
				branch,
				file,
				commit: commit.hash,
				answers,
				ports,
				anotherCopy
			})
		);
	}

	/** Tells where an app comes from; null when it follows no repository. */
	async origin(projectId: string, refresh = false): Promise<ProjectOrigin | null> {
		return this.handleResponse(this.api.get(`/install/origins/${encodeURIComponent(projectId)}`, { params: { refresh } }));
	}

	async previewVersion(projectId: string, commit: string, context: InstallContext): Promise<OriginChange> {
		return this.handleResponse(this.api.post(`/install/origins/${encodeURIComponent(projectId)}/versions/${commit}`, context));
	}

	async changeVersion(
		projectId: string,
		commit: string,
		context: InstallContext,
		answers: Record<string, string>
	): Promise<InstallJob> {
		return this.handleResponse(
			this.api.post(`/install/origins/${encodeURIComponent(projectId)}`, { ...context, commit, answers })
		);
	}

	/** Finds the website in an archive that was uploaded, or what prevents it from being shown. */
	async planSite(uploadId: string): Promise<SitePlan> {
		return this.handleResponse(this.api.post('/install/sites/plan', { uploadId }));
	}

	async installSite(name: string, uploadId: string, context: InstallContext): Promise<InstallJob> {
		return this.handleResponse(this.api.post('/install/sites', { ...context, name, uploadId }));
	}

	async replaceSite(projectId: string, uploadId: string, context: InstallContext): Promise<InstallJob> {
		return this.handleResponse(this.api.post(`/install/sites/${encodeURIComponent(projectId)}`, { ...context, uploadId }));
	}

	/** Shows again the version of a website that came before. */
	async takeSiteBack(projectId: string, context: InstallContext): Promise<InstallJob> {
		return this.handleResponse(this.api.post(`/install/sites/${encodeURIComponent(projectId)}/back`, context));
	}

	async adGuard(id: string, settings?: { username: string; language: string }): Promise<AdGuardState> {
		return this.handleResponse(
			this.api.post(
				`/install/adguard/${encodeURIComponent(id)}`,
				settings ? { action: 'configure', ...settings } : { action: 'check' }
			)
		);
	}

	/** The installs that go on, and those that ended without the person looking. */
	async jobs(): Promise<InstallJob[]> {
		return this.handleResponse(this.api.get('/install/jobs'));
	}

	/** How an install goes. Its end is told once: say `away` when nobody looks. */
	async job(id: string, away = false): Promise<InstallJob> {
		return this.handleResponse(this.api.get(`/install/jobs/${encodeURIComponent(id)}`, { params: { away } }));
	}
}

export const installService = new InstallService();
