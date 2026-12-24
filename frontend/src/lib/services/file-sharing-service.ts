import type { FileSharing, FileSharingChange, ServerFolders } from '#lib/types/file-sharing.js';

import BaseAPIService from './api-service';

// « Partage de fichiers » belongs to the Nestor server, not to an environment, so these calls take no environment.
class FileSharingService extends BaseAPIService {
	async get(): Promise<FileSharing> {
		return this.handleResponse(this.api.get('/file-sharing'));
	}

	async save(change: FileSharingChange): Promise<FileSharing> {
		return this.handleResponse(this.api.put('/file-sharing', change));
	}

	async start(): Promise<FileSharing> {
		return this.handleResponse(this.api.post('/file-sharing/start'));
	}

	async stop(): Promise<FileSharing> {
		return this.handleResponse(this.api.post('/file-sharing/stop'));
	}

	async folders(path: string): Promise<ServerFolders> {
		return this.handleResponse(this.api.get('/file-sharing/folders', { params: { path } }));
	}
}

export const fileSharingService = new FileSharingService();
