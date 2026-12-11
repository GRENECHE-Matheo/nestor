import { queryOptions } from '@tanstack/svelte-query';

import { queryKeys } from '#lib/query/query-keys.js';
import { minecraftService } from '#lib/services/minecraft-service.js';

export function minecraftServersQuery() {
	return queryOptions({
		queryKey: queryKeys.minecraft.servers,
		queryFn: () => minecraftService.list()
	});
}
