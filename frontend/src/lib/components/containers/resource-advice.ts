import type { ContainerResourceLimits, ContainerResources, ContainerStatsHistorySample } from '#lib/types/container.js';

export const SAMPLE_COUNT = 15;

// Fit a straight line to the recent load and project five samples ahead.
// Never size below an observed peak, even when the trend is falling.
function projectedPeak(values: number[]): number {
	const middle = (values.length - 1) / 2;
	const mean = values.reduce((sum, value) => sum + value, 0) / values.length;
	let covariance = 0;
	let variance = 0;
	for (const [index, value] of values.entries()) {
		covariance += (index - middle) * (value - mean);
		variance += (index - middle) ** 2;
	}
	return Math.max(...values, mean + (covariance / variance) * (middle + 5));
}

export function suggestLimits(
	current: ContainerResources,
	samples: ContainerStatsHistorySample[],
	javaRoomMb: number | null
): ContainerResourceLimits | null {
	if (samples.length < SAMPLE_COUNT || !(current.hostCpus >= 1 && current.hostMemoryMb > 0)) return null;
	// The stream reports tenths of a percent of the whole machine, not of one core.
	const cpu = samples.map((sample) => (sample.cpuTenths * current.hostCpus) / 1000);
	const memory = samples.map((sample) => sample.memoryUsageBytes / (1024 * 1024));
	if (
		cpu.some((value) => !Number.isFinite(value) || value < 0 || value > current.hostCpus) ||
		memory.some((value) => !Number.isFinite(value) || value <= 0)
	)
		return null;

	// Leave at least one core and 50% headroom. A full-host limit is reported as unlimited.
	const cpuTarget = Math.max(1, Math.ceil(projectedPeak(cpu) * 1.5 * 4) / 4);
	let cpus = current.cpus;
	if (Math.max(...cpu) > 0) cpus = cpuTarget >= current.hostCpus ? 0 : cpuTarget;
	// A short quiet period cannot establish a safe memory ceiling. Only relax an existing one.
	let memoryMb = current.memoryMb;
	if (memoryMb > 0) {
		const target = Math.max(javaRoomMb ?? 0, Math.ceil((projectedPeak(memory) * 1.5) / 256) * 256);
		if (target > memoryMb && target < current.hostMemoryMb) memoryMb = target;
	}
	return { cpus, memoryMb };
}
