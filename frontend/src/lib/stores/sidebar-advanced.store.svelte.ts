import { PersistedState } from 'runed';

/** Whether the "Advanced" menu entries are shown, in the sidebar and the mobile menu alike; kept per device. */
export const sidebarAdvancedStore = new PersistedState<boolean>('nestor.sidebar.advanced', false);
