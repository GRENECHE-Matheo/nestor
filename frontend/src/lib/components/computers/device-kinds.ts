import {
	CameraIcon,
	ComputerIcon,
	DevicesIcon,
	GamepadIcon,
	LaptopIcon,
	PrinterIcon,
	RouterIcon,
	ServerIcon,
	SmartHomeIcon,
	SmartphoneIcon,
	SpeakerIcon,
	TabletIcon,
	TvIcon,
	type IconType
} from '#lib/icons/index.js';
import { m } from '#lib/paraglide/messages.js';
import type { DeviceKind, NetworkDevice } from '#lib/types/computer.js';

export interface KindInfo {
	icon: IconType;
	label: () => string;
	/** Whether it is a computer, which « Mes PC » can wake up. */
	pc: boolean;
}

const KINDS: Record<DeviceKind, KindInfo> = {
	router: { icon: RouterIcon, label: m.network_kind_router, pc: false },
	server: { icon: ServerIcon, label: m.network_kind_server, pc: true },
	computer: { icon: ComputerIcon, label: m.network_kind_computer, pc: true },
	laptop: { icon: LaptopIcon, label: m.network_kind_laptop, pc: true },
	phone: { icon: SmartphoneIcon, label: m.network_kind_phone, pc: false },
	tablet: { icon: TabletIcon, label: m.network_kind_tablet, pc: false },
	console: { icon: GamepadIcon, label: m.network_kind_console, pc: false },
	tv: { icon: TvIcon, label: m.network_kind_tv, pc: false },
	printer: { icon: PrinterIcon, label: m.network_kind_printer, pc: false },
	speaker: { icon: SpeakerIcon, label: m.network_kind_speaker, pc: false },
	camera: { icon: CameraIcon, label: m.network_kind_camera, pc: false },
	smart: { icon: SmartHomeIcon, label: m.network_kind_smart, pc: false }
};

const UNKNOWN: KindInfo = { icon: DevicesIcon, label: m.network_kind_unknown, pc: false };

export function kindInfo(kind?: DeviceKind): KindInfo {
	return (kind && KINDS[kind]) || UNKNOWN;
}

/** The name shown for a device: the one it gave, else what it is and who made it, such as « PC MSI ». */
export function deviceLabel(device: NetworkDevice): string {
	if (device.router) return m.network_box();
	if (device.self) return m.network_self();
	if (device.name) return device.name;
	if (!device.kind && !device.vendor) return m.network_unknown_device();
	return [kindInfo(device.kind).label(), device.vendor].filter(Boolean).join(' ');
}

/** The second line under a device: what it is and its maker when its name does not say it, else its address. */
export function deviceDetail(device: NetworkDevice): string {
	if (device.router) return device.vendor ?? device.ip;
	if (device.self || !device.name) return device.ip;
	return [kindInfo(device.kind).label(), device.vendor].filter(Boolean).join(' · ');
}

/** A MAC address reduced to its digits, to compare two spellings of the same card. */
export function macKey(mac: string): string {
	return mac.toUpperCase().replace(/[^0-9A-F]/g, '');
}
