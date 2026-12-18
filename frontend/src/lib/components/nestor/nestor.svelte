<script lang="ts" module>
	/** What Nestor is doing: each pose has its own small animation. */
	export type NestorPose = 'idle' | 'work' | 'search' | 'happy' | 'oops' | 'sleep' | 'wave' | 'take';
</script>

<script lang="ts">
	import { onMount } from 'svelte';
	import { prefersReducedMotion } from 'svelte/motion';

	import userStore from '#lib/stores/user-store.svelte.js';

	/**
	 * Nestor, the otter of the logo, drawn as a character. The face is drawn over the head (no holes cut in it), so
	 * nothing of it is lost while he moves; he stands still when the user prefers less motion, turned animations off,
	 * or when off-screen / hidden so idle pages use zero GPU.
	 */
	let {
		pose = 'idle',
		size = 96,
		label,
		animate = true,
		class: className = ''
	}: {
		pose?: NestorPose;
		/** Width in pixels. */
		size?: number;
		/** Said by screen readers; without it Nestor is decoration. */
		label?: string;
		/** `true` animates while visible, `'hover'` animates only on hover/focus (0% idle GPU), `false` stays still. */
		animate?: boolean | 'hover';
		class?: string;
	} = $props();

	const HEAD = 'M50 20C72 20 92 31 92 49C93 61 87 69 80 73C70 76 30 76 20 73C13 69 7 61 8 49C8 31 28 20 50 20Z';
	const TORSO = 'M20 73C17 82 11 91 5 100L95 100C89 91 83 82 80 73L76 62L24 62Z';
	const NOSE = 'M39 54C39 49.5 61 49.5 61 54C61 58.5 54.5 61.5 50 61.5C45.5 61.5 39 58.5 39 54Z';
	const COLLAR = 'M27 75C38 83 62 83 73 75';
	const SPARK = 'M0 -5L1.3 -1.3L5 0L1.3 1.3L0 5L-1.3 1.3L-5 0L-1.3 -1.3Z';
	const MOUTHS = {
		calm: 'M50 61L50 65.5M50 65.5C48 69.5 43 70.5 40 67.5M50 65.5C52 69.5 57 70.5 60 67.5',
		smile: 'M50 61L50 64M41 66Q50 75 59 66',
		wavy: 'M50 61L50 65M42 69Q46 66 50 69Q54 72 58 69'
	};
	const DOTS = [
		[33, 60],
		[30, 64.5],
		[35, 65.5],
		[67, 60],
		[70, 64.5],
		[65, 65.5]
	] as const;

	let svgEl = $state<SVGSVGElement | null>(null);
	let visible = $state(true);
	let pageHidden = $state(false);

	onMount(() => {
		pageHidden = document.hidden;
		const onVisibility = () => {
			pageHidden = document.hidden;
		};
		document.addEventListener('visibilitychange', onVisibility);
		let observer: IntersectionObserver | null = null;
		if (svgEl && typeof IntersectionObserver !== 'undefined') {
			observer = new IntersectionObserver(
				(entries) => {
					visible = entries.some((entry) => entry.isIntersecting);
				},
				{ threshold: 0 }
			);
			observer.observe(svgEl);
		}
		return () => {
			document.removeEventListener('visibilitychange', onVisibility);
			observer?.disconnect();
		};
	});

	const hoverOnly = $derived(animate === 'hover');
	const still = $derived(
		animate === false ||
			prefersReducedMotion.current ||
			userStore.current?.preferences?.animationsEnabled === false ||
			pageHidden ||
			!visible
	);
	const eyes = $derived(
		pose === 'happy' || pose === 'wave' ? 'happy' : pose === 'sleep' ? 'closed' : pose === 'oops' ? 'worried' : 'round'
	);
	const mouth = $derived(pose === 'happy' || pose === 'wave' ? MOUTHS.smile : pose === 'oops' ? MOUTHS.wavy : MOUTHS.calm);
	// Worried eyes sit a little lower and smaller.
	const eyeY = $derived(eyes === 'worried' ? 44 : 43);
	const eyeR = $derived(eyes === 'worried' ? 4 : 4.6);
</script>

<svg
	bind:this={svgEl}
	class="nestor p-{pose} {className}"
	class:still
	class:hover-only={hoverOnly}
	viewBox="-14 -18 128 122"
	width={size}
	height={Math.round((size * 122) / 128)}
	role={label ? 'img' : undefined}
	aria-label={label}
	aria-hidden={label ? undefined : 'true'}
>
	<g class="n-all">
		{#if pose === 'wave'}
			<g class="n-arm">
				<path class="s-p" d="M83 88Q95 78 99 60" fill="none" stroke-width="9" stroke-linecap="round" />
				<g class="n-hand"><circle class="f-p" cx="100" cy="55" r="7.5" /></g>
			</g>
		{/if}
		<g class="n-torso">
			<path class="f-p" d={TORSO} />
			<path class="s-ink" d={COLLAR} fill="none" stroke-width="2.6" stroke-linecap="round" />
		</g>
		<g class="n-ride">
			<g class="n-head">
				<g class="n-cheeks">
					<g class="n-whisk-l">
						<path class="s-p" d="M12 58L1 55M13 63L1 64.5" fill="none" stroke-width="2.2" stroke-linecap="round" />
					</g>
					<g class="n-whisk-r">
						<path class="s-p" d="M88 58L99 55M87 63L99 64.5" fill="none" stroke-width="2.2" stroke-linecap="round" />
					</g>
				</g>
				<g class="n-ear-l"><circle class="f-p" cx="11" cy="40" r="6.2" /></g>
				<g class="n-ear-r"><circle class="f-p" cx="89" cy="40" r="6.2" /></g>
				<path class="f-p" d={HEAD} />
				<g class="n-ear-l"><circle class="f-ink" cx="11.3" cy="40.3" r="2.6" /></g>
				<g class="n-ear-r"><circle class="f-ink" cx="88.7" cy="40.3" r="2.6" /></g>
				<g class="n-face">
					<g class="n-gaze">
						<g class="n-eyes">
							{#if eyes === 'happy'}
								<path
									class="s-ink"
									d="M30 45.5Q35 38.5 40 45.5M60 45.5Q65 38.5 70 45.5"
									fill="none"
									stroke-width="2.8"
									stroke-linecap="round"
								/>
							{:else if eyes === 'closed'}
								<path
									class="s-ink"
									d="M30 42.5Q35 47.5 40 42.5M60 42.5Q65 47.5 70 42.5"
									fill="none"
									stroke-width="2.6"
									stroke-linecap="round"
								/>
							{:else}
								<circle class="f-ink" cx="35" cy={eyeY} r={eyeR} />
								<circle class="f-ink" cx="65" cy={eyeY} r={eyeR} />
								<circle class="f-white" cx="36.6" cy={eyeY - 1.7} r="1.3" opacity=".9" />
								<circle class="f-white" cx="66.6" cy={eyeY - 1.7} r="1.3" opacity=".9" />
								{#if eyes === 'worried'}
									<path class="s-ink" d="M29 37L39 33.5M71 37L61 33.5" fill="none" stroke-width="2.4" stroke-linecap="round" />
								{/if}
							{/if}
						</g>
					</g>
					<g class="n-snout">
						{#each DOTS as [cx, cy] (`${cx}-${cy}`)}
							<circle class="f-ink" {cx} {cy} r="1.6" />
						{/each}
						<path class="f-ink" d={NOSE} />
						<ellipse class="f-white" cx="45.5" cy="53.2" rx="2.4" ry="1.2" opacity=".35" />
						<path class="s-ink" d={mouth} fill="none" stroke-width="2.6" stroke-linecap="round" />
					</g>
				</g>
			</g>
		</g>
	</g>

	{#if pose === 'work'}
		<g class="n-bubble">
			<rect class="f-card s-p" x="68" y="-15" width="40" height="19" rx="9.5" stroke-width="2.2" />
			<circle class="f-p" cx="70" cy="9" r="2.2" />
			<circle class="n-dot f-p" cx="79" cy="-5.5" r="2.7" />
			<circle class="n-dot d1 f-p" cx="88" cy="-5.5" r="2.7" />
			<circle class="n-dot d2 f-p" cx="97" cy="-5.5" r="2.7" />
		</g>
	{:else if pose === 'search'}
		<g class="n-lens">
			<path class="s-ink" d="M72.5 50.5L87 65" stroke-width="9" stroke-linecap="round" />
			<path class="s-p" d="M72.5 50.5L87 65" stroke-width="5.5" stroke-linecap="round" />
			<circle class="f-glass s-ink" cx="65" cy="43" r="10.5" stroke-width="5.5" />
			<circle class="s-p" cx="65" cy="43" r="10.5" fill="none" stroke-width="2.4" />
		</g>
	{:else if pose === 'happy'}
		<g transform="translate(2 22)"><path class="n-spark d0 f-p" d={SPARK} /></g>
		<g transform="translate(96 12) scale(1.2)"><path class="n-spark d1 f-p" d={SPARK} /></g>
		<g transform="translate(107 38) scale(.8)"><path class="n-spark d2 f-p" d={SPARK} /></g>
	{:else if pose === 'oops'}
		<path class="n-drop f-drop s-ink" d="M90 18C93 23 94 26 90 28C86 26 87 23 90 18Z" stroke-width="1.4" />
	{:else if pose === 'sleep'}
		<text class="n-z f-p" x="80" y="14" font-size="10" font-weight="700">z</text>
		<text class="n-z d1 f-p" x="88" y="4" font-size="12" font-weight="700">z</text>
		<text class="n-z d2 f-p" x="97" y="-6" font-size="14" font-weight="700">z</text>
	{:else if pose === 'take'}
		<g class="n-tile">
			<rect class="f-card s-p" x="38" y="71" width="24" height="22" rx="5" stroke-width="2.4" />
			<g class="f-p">
				<rect x="43" y="76" width="5.5" height="5" rx="1.2" />
				<rect x="51.5" y="76" width="5.5" height="5" rx="1.2" />
				<rect x="43" y="83.5" width="5.5" height="5" rx="1.2" />
				<rect x="51.5" y="83.5" width="5.5" height="5" rx="1.2" />
			</g>
			<g class="n-badge">
				<circle class="f-p s-ink" cx="62" cy="71" r="6" stroke-width="1.6" />
				<path
					class="s-ink"
					d="M59.2 71.2L61.1 73.1L64.7 69.1"
					fill="none"
					stroke-width="1.8"
					stroke-linecap="round"
					stroke-linejoin="round"
				/>
			</g>
		</g>
		<g class="n-paws">
			<ellipse class="f-p s-ink" cx="37" cy="93" rx="7" ry="5" stroke-width="1.8" />
			<ellipse class="f-p s-ink" cx="63" cy="93" rx="7" ry="5" stroke-width="1.8" />
		</g>
	{/if}
</svg>

<style>
	.nestor * {
		transform-box: view-box;
	}
	.nestor text {
		font-family: inherit;
	}
	.n-all,
	.n-torso {
		transform-origin: 50px 100px;
	}
	.n-head {
		transform-origin: 50px 72px;
	}
	.n-eyes {
		transform-origin: 50px 43px;
	}
	.n-ear-l {
		transform-origin: 14px 46px;
	}
	.n-ear-r {
		transform-origin: 86px 46px;
	}
	.n-whisk-l {
		transform-origin: 14px 60px;
	}
	.n-whisk-r {
		transform-origin: 86px 60px;
	}
	.n-arm {
		transform-origin: 83px 88px;
	}
	.n-hand {
		transform-origin: 99px 60px;
	}
	.n-lens {
		transform-origin: 65px 43px;
	}
	.n-face {
		transform-origin: 50px 52px;
	}
	.n-spark,
	.n-dot,
	.n-badge,
	.n-z,
	.n-drop {
		transform-box: fill-box;
		transform-origin: center;
	}
	@keyframes breathe {
		0%,
		100% {
			transform: scale(1, 1);
		}
		50% {
			transform: scale(0.992, 1.028);
		}
	}
	@keyframes ride {
		0%,
		100% {
			transform: translateY(0);
		}
		50% {
			transform: translateY(-0.9px);
		}
	}
	@keyframes blink {
		0%,
		7%,
		10%,
		58%,
		61%,
		63%,
		66%,
		100% {
			transform: scaleY(1);
		}
		8.5%,
		59.5%,
		64.5% {
			transform: scaleY(0.08);
		}
	}
	@keyframes look {
		0%,
		6%,
		48%,
		54%,
		96%,
		100% {
			transform: rotate(0);
		}
		18%,
		40% {
			transform: rotate(1.2deg);
		}
		66%,
		88% {
			transform: rotate(-1deg);
		}
	}
	@keyframes turn {
		0%,
		6%,
		48%,
		54%,
		96%,
		100% {
			transform: translate(0, 0);
		}
		18%,
		40% {
			transform: translate(2.2px, 0);
		}
		66%,
		88% {
			transform: translate(-2.2px, 0.3px);
		}
	}
	@keyframes snout {
		0%,
		6%,
		48%,
		54%,
		96%,
		100% {
			transform: translateX(0);
		}
		18%,
		40% {
			transform: translateX(1.3px);
		}
		66%,
		88% {
			transform: translateX(-1.3px);
		}
	}
	@keyframes cheeks {
		0%,
		6%,
		48%,
		54%,
		96%,
		100% {
			transform: translateX(0);
		}
		18%,
		40% {
			transform: translateX(0.8px);
		}
		66%,
		88% {
			transform: translateX(-0.8px);
		}
	}
	@keyframes gaze {
		0%,
		4%,
		46%,
		52%,
		94%,
		100% {
			transform: translateX(0);
		}
		16%,
		40% {
			transform: translateX(1.8px);
		}
		64%,
		88% {
			transform: translateX(-1.8px);
		}
	}
	@keyframes flickr {
		0%,
		80%,
		100% {
			transform: rotate(0);
		}
		84% {
			transform: rotate(16deg);
		}
		88% {
			transform: rotate(-5deg);
		}
		92% {
			transform: rotate(7deg);
		}
		96% {
			transform: rotate(-2deg);
		}
	}
	@keyframes flickl {
		0%,
		80%,
		100% {
			transform: rotate(0);
		}
		84% {
			transform: rotate(-16deg);
		}
		88% {
			transform: rotate(5deg);
		}
		92% {
			transform: rotate(-7deg);
		}
		96% {
			transform: rotate(2deg);
		}
	}
	@keyframes sway {
		0%,
		100% {
			transform: rotate(-1.6deg);
		}
		50% {
			transform: rotate(1.6deg);
		}
	}
	.p-idle .n-torso,
	.p-work .n-torso,
	.p-search .n-torso,
	.p-take .n-torso,
	.p-wave .n-torso {
		animation: breathe 3.6s ease-in-out infinite;
	}
	.p-idle .n-ride,
	.p-work .n-ride,
	.p-search .n-ride,
	.p-take .n-ride,
	.p-wave .n-ride {
		animation: ride 3.6s ease-in-out infinite;
	}
	.p-idle .n-ear-r,
	.p-work .n-ear-r,
	.p-search .n-ear-r,
	.p-take .n-ear-r,
	.p-wave .n-ear-r {
		animation: flickr 4.7s ease-out infinite;
	}
	.p-idle .n-ear-l,
	.p-work .n-ear-l,
	.p-search .n-ear-l,
	.p-take .n-ear-l,
	.p-wave .n-ear-l {
		animation: flickl 7.3s ease-out -3s infinite;
	}
	.n-whisk-l {
		animation: sway 4.2s ease-in-out infinite;
	}
	.n-whisk-r {
		animation: sway 4.2s ease-in-out -2.1s infinite;
	}
	.p-idle .n-head {
		animation: look 9s ease-in-out infinite;
	}
	.p-idle .n-face {
		animation: turn 9s ease-in-out 0.12s infinite;
	}
	.p-idle .n-snout {
		animation: snout 9s ease-in-out 0.12s infinite;
	}
	.p-idle .n-cheeks {
		animation: cheeks 9s ease-in-out 0.12s infinite;
	}
	.p-idle .n-gaze {
		animation: gaze 9s ease-in-out infinite;
	}
	.p-idle .n-eyes,
	.p-search .n-eyes {
		animation: blink 5.5s linear infinite;
	}
	@keyframes read {
		0% {
			transform: translate(-2.4px, 0);
		}
		40% {
			transform: translate(2.4px, 0);
		}
		46% {
			transform: translate(-2.4px, 1.2px);
		}
		86% {
			transform: translate(2.4px, 1.2px);
		}
		92%,
		100% {
			transform: translate(-2.4px, 0);
		}
	}
	@keyframes nod {
		0%,
		100% {
			transform: rotate(0) translateY(0.6px);
		}
		46% {
			transform: rotate(1.2deg) translateY(1px);
		}
		92% {
			transform: rotate(-0.6deg) translateY(0.4px);
		}
	}
	@keyframes dot {
		0%,
		55%,
		100% {
			transform: translateY(0) scale(0.85);
			opacity: 0.45;
		}
		25% {
			transform: translateY(-3px) scale(1.1);
			opacity: 1;
		}
	}
	.p-work .n-gaze {
		animation: read 3s ease-in-out infinite;
	}
	.p-work .n-head {
		animation: nod 3s ease-in-out infinite;
	}
	.p-work .n-face {
		transform: translateY(0.9px);
	}
	.p-work .n-eyes {
		animation: blink 6.2s linear -2s infinite;
	}
	.n-dot {
		animation: dot 1.3s ease-in-out infinite;
	}
	.n-bubble {
		animation: ride 2.4s ease-in-out infinite;
	}
	@keyframes lens {
		0%,
		8% {
			transform: translate(0, 0) rotate(0);
		}
		30% {
			transform: translate(-15px, -6px) rotate(-8deg);
		}
		50%,
		58% {
			transform: translate(-30px, 0) rotate(0);
		}
		80% {
			transform: translate(-15px, -5px) rotate(6deg);
		}
		100% {
			transform: translate(0, 0) rotate(0);
		}
	}
	@keyframes seek {
		0%,
		8%,
		100% {
			transform: translateX(2px);
		}
		30% {
			transform: translate(-0.5px, -1px);
		}
		50%,
		58% {
			transform: translateX(-2px);
		}
		80% {
			transform: translate(0.5px, -1px);
		}
	}
	@keyframes lean {
		0%,
		8%,
		100% {
			transform: rotate(1.2deg);
		}
		50%,
		58% {
			transform: rotate(-1.2deg);
		}
	}
	@keyframes seekface {
		0%,
		8%,
		100% {
			transform: translateX(2px);
		}
		50%,
		58% {
			transform: translateX(-2px);
		}
	}
	@keyframes seeksnout {
		0%,
		8%,
		100% {
			transform: translateX(1.1px);
		}
		50%,
		58% {
			transform: translateX(-1.1px);
		}
	}
	.p-search .n-lens {
		animation: lens 3.4s ease-in-out infinite;
	}
	.p-search .n-gaze {
		animation: seek 3.4s ease-in-out 0.15s infinite;
	}
	.p-search .n-head {
		animation: lean 3.4s ease-in-out 0.3s infinite;
	}
	.p-search .n-face {
		animation: seekface 3.4s ease-in-out 0.25s infinite;
	}
	.p-search .n-snout {
		animation: seeksnout 3.4s ease-in-out 0.25s infinite;
	}
	@keyframes jump {
		0%,
		82%,
		100% {
			transform: translateY(0) scale(1, 1);
		}
		10% {
			transform: translateY(1.5px) scale(1.05, 0.93);
			animation-timing-function: cubic-bezier(0.2, 0.8, 0.4, 1);
		}
		28% {
			transform: translateY(-10px) scale(0.96, 1.05);
			animation-timing-function: ease-out;
		}
		38% {
			transform: translateY(-11px) scale(1, 1);
			animation-timing-function: ease-in;
		}
		50% {
			transform: translateY(0) scale(0.97, 1.03);
		}
		56% {
			transform: translateY(1px) scale(1.06, 0.93);
		}
		66% {
			transform: translateY(0) scale(0.99, 1.015);
		}
		74% {
			transform: translateY(0) scale(1.005, 0.995);
		}
	}
	@keyframes flopl {
		0%,
		50%,
		82%,
		100% {
			transform: rotate(0);
		}
		58% {
			transform: rotate(-15deg);
		}
		66% {
			transform: rotate(6deg);
		}
		74% {
			transform: rotate(-2deg);
		}
	}
	@keyframes flopr {
		0%,
		50%,
		82%,
		100% {
			transform: rotate(0);
		}
		58% {
			transform: rotate(15deg);
		}
		66% {
			transform: rotate(-6deg);
		}
		74% {
			transform: rotate(2deg);
		}
	}
	@keyframes twinkle {
		0%,
		100% {
			transform: scale(0) rotate(0);
			opacity: 0;
		}
		40% {
			transform: scale(1.15) rotate(45deg);
			opacity: 1;
		}
		70% {
			transform: scale(0.9) rotate(80deg);
			opacity: 0.9;
		}
	}
	@keyframes upface {
		0%,
		82%,
		100% {
			transform: translateY(0);
		}
		10% {
			transform: translateY(0.8px);
		}
		28%,
		38% {
			transform: translateY(-1.2px);
		}
		56% {
			transform: translateY(0.8px);
		}
		66% {
			transform: translateY(0);
		}
	}
	.p-happy .n-all {
		animation: jump 1.9s ease-in-out infinite;
	}
	.p-happy .n-face {
		animation: upface 1.9s ease-in-out infinite;
	}
	.p-happy .n-ear-l {
		animation: flopl 1.9s ease-out infinite;
	}
	.p-happy .n-ear-r {
		animation: flopr 1.9s ease-out infinite;
	}
	.n-spark {
		animation: twinkle 1.9s ease-in-out infinite;
	}
	@keyframes flinch {
		0% {
			transform: scale(1, 1);
		}
		5% {
			transform: scale(1.03, 0.955);
		}
		11% {
			transform: scale(0.99, 1.02);
		}
		17%,
		100% {
			transform: scale(1, 1);
		}
	}
	@keyframes shrug {
		0%,
		10% {
			transform: scale(1, 1);
		}
		22%,
		62% {
			transform: scale(0.985, 1.04);
		}
		78%,
		100% {
			transform: scale(1, 1.012);
		}
	}
	@keyframes sink {
		0%,
		8% {
			transform: translateY(0) rotate(0);
		}
		22%,
		62% {
			transform: translateY(2.4px) rotate(-1.6deg);
		}
		78%,
		100% {
			transform: translateY(1.4px) rotate(-0.8deg);
		}
	}
	@keyframes away {
		0%,
		10% {
			transform: translate(0, 0);
		}
		24%,
		58% {
			transform: translate(-2.4px, 1px);
		}
		72%,
		100% {
			transform: translate(-0.4px, 0.5px);
		}
	}
	@keyframes awaysnout {
		0%,
		10% {
			transform: translateX(0);
		}
		24%,
		58% {
			transform: translateX(-1.2px);
		}
		72%,
		100% {
			transform: translateX(-0.2px);
		}
	}
	@keyframes glance {
		0%,
		10% {
			transform: translate(0, 0);
		}
		22%,
		56% {
			transform: translate(-1.6px, 1.4px);
		}
		66%,
		100% {
			transform: translate(0.7px, -0.3px);
		}
	}
	@keyframes oblink {
		0%,
		63%,
		67%,
		100% {
			transform: scaleY(1);
		}
		65% {
			transform: scaleY(0.1);
		}
	}
	@keyframes droopl {
		0% {
			transform: rotate(-6deg);
		}
		6% {
			transform: rotate(5deg);
		}
		20% {
			transform: rotate(-31deg);
		}
		26% {
			transform: rotate(-26deg);
		}
		32%,
		100% {
			transform: rotate(-29deg);
		}
	}
	@keyframes droopr {
		0% {
			transform: rotate(6deg);
		}
		6% {
			transform: rotate(-5deg);
		}
		20% {
			transform: rotate(31deg);
		}
		26% {
			transform: rotate(26deg);
		}
		32%,
		100% {
			transform: rotate(29deg);
		}
	}
	@keyframes drop {
		0%,
		24% {
			transform: translate(0, -2px) scale(0.5);
			opacity: 0;
		}
		32% {
			transform: translate(0, 0) scale(1);
			opacity: 1;
			animation-timing-function: cubic-bezier(0.55, 0, 1, 0.45);
		}
		100% {
			transform: translate(2px, 15px) scale(0.85);
			opacity: 0;
		}
	}
	.p-oops .n-all {
		animation: flinch 3.2s ease-out infinite;
	}
	.p-oops .n-torso {
		animation: shrug 3.2s ease-in-out infinite;
	}
	.p-oops .n-head {
		animation: sink 3.2s ease-in-out infinite;
	}
	.p-oops .n-face {
		animation: away 3.2s ease-in-out infinite;
	}
	.p-oops .n-snout {
		animation: awaysnout 3.2s ease-in-out infinite;
	}
	.p-oops .n-cheeks {
		animation: awaysnout 3.2s ease-in-out infinite;
	}
	.p-oops .n-gaze {
		animation: glance 3.2s ease-in-out infinite;
	}
	.p-oops .n-eyes {
		animation: oblink 3.2s linear infinite;
	}
	.p-oops .n-ear-l {
		animation: droopl 3.2s ease-out infinite;
	}
	.p-oops .n-ear-r {
		animation: droopr 3.2s ease-out infinite;
	}
	.n-drop {
		animation: drop 3.2s infinite;
	}
	@keyframes deep {
		0%,
		100% {
			transform: scale(1, 1);
		}
		45% {
			transform: scale(0.988, 1.04);
		}
	}
	@keyframes doze {
		0% {
			transform: rotate(-1deg) translateY(0);
		}
		70% {
			transform: rotate(-2.6deg) translateY(1.6px);
			animation-timing-function: cubic-bezier(0.3, 1.6, 0.6, 1);
		}
		78% {
			transform: rotate(-0.8deg) translateY(0.2px);
		}
		100% {
			transform: rotate(-1deg) translateY(0);
		}
	}
	@keyframes nodface {
		0% {
			transform: translateY(0) scaleY(1);
		}
		70% {
			transform: translateY(2.6px) scaleY(0.96);
			animation-timing-function: cubic-bezier(0.3, 1.6, 0.6, 1);
		}
		78% {
			transform: translateY(0.2px) scaleY(1);
		}
		100% {
			transform: translateY(0) scaleY(1);
		}
	}
	@keyframes zz {
		0% {
			transform: translate(0, 4px) scale(0.5);
			opacity: 0;
		}
		20% {
			opacity: 1;
		}
		50% {
			transform: translate(4px, -6px) scale(0.9);
		}
		75% {
			transform: translate(1px, -12px) scale(1.05);
			opacity: 0.8;
		}
		100% {
			transform: translate(5px, -18px) scale(1.2);
			opacity: 0;
		}
	}
	.p-sleep .n-torso {
		animation: deep 4.5s ease-in-out infinite;
	}
	.p-sleep .n-head {
		animation: doze 6s ease-in-out infinite;
	}
	.p-sleep .n-face {
		animation: nodface 6s ease-in-out infinite;
	}
	.n-z {
		animation: zz 3.6s ease-out infinite;
	}
	@keyframes wave {
		0%,
		8% {
			transform: rotate(0);
		}
		18% {
			transform: rotate(-16deg);
		}
		28% {
			transform: rotate(12deg);
		}
		38% {
			transform: rotate(-14deg);
		}
		48% {
			transform: rotate(9deg);
		}
		58%,
		100% {
			transform: rotate(0);
		}
	}
	@keyframes hand {
		0%,
		10% {
			transform: rotate(0);
		}
		20% {
			transform: rotate(12deg);
		}
		30% {
			transform: rotate(-12deg);
		}
		40% {
			transform: rotate(10deg);
		}
		50% {
			transform: rotate(-8deg);
		}
		60% {
			transform: rotate(3deg);
		}
		66%,
		100% {
			transform: rotate(0);
		}
	}
	@keyframes tilt {
		0%,
		100% {
			transform: rotate(0);
		}
		16%,
		62% {
			transform: rotate(2.5deg);
		}
	}
	@keyframes towards {
		0%,
		100% {
			transform: translateX(0);
		}
		16%,
		62% {
			transform: translateX(1.6px);
		}
	}
	.p-wave .n-arm {
		animation: wave 2.6s ease-in-out infinite;
	}
	.p-wave .n-hand {
		animation: hand 2.6s ease-in-out 0.08s infinite;
	}
	.p-wave .n-head {
		animation: tilt 2.6s ease-in-out infinite;
	}
	.p-wave .n-face {
		animation: towards 2.6s ease-in-out 0.06s infinite;
	}
	@keyframes fall {
		0%,
		6% {
			transform: translateY(-100px);
			opacity: 0;
		}
		10% {
			transform: translateY(-92px);
			opacity: 1;
			animation-timing-function: cubic-bezier(0.55, 0, 1, 0.45);
		}
		32% {
			transform: translateY(0);
		}
		36% {
			transform: translateY(2.5px);
		}
		42%,
		86% {
			transform: translateY(0);
			opacity: 1;
		}
		94%,
		100% {
			transform: translateY(0);
			opacity: 0;
		}
	}
	@keyframes catchp {
		0%,
		22% {
			transform: translateY(0);
		}
		30% {
			transform: translateY(-3px);
		}
		34% {
			transform: translateY(2.5px);
		}
		42%,
		100% {
			transform: translateY(0);
		}
	}
	@keyframes impact {
		0%,
		31%,
		48%,
		100% {
			transform: scale(1, 1);
		}
		35% {
			transform: scale(1.03, 0.965);
		}
		41% {
			transform: scale(0.995, 1.01);
		}
	}
	@keyframes track {
		0%,
		8% {
			transform: translateY(-2.6px);
		}
		32% {
			transform: translateY(1.2px);
		}
		40%,
		100% {
			transform: translateY(0.4px);
		}
	}
	@keyframes yes {
		0%,
		40%,
		60%,
		100% {
			transform: translateY(0);
		}
		46% {
			transform: translateY(0.8px);
		}
		53% {
			transform: translateY(-0.3px);
		}
	}
	@keyframes yesface {
		0%,
		40%,
		60%,
		100% {
			transform: translateY(0) scaleY(1);
		}
		46% {
			transform: translateY(2.2px) scaleY(0.965);
		}
		53% {
			transform: translateY(-0.6px) scaleY(1.01);
		}
	}
	@keyframes badge {
		0%,
		50% {
			transform: scale(0);
		}
		56% {
			transform: scale(1.3);
		}
		61% {
			transform: scale(0.92);
		}
		66%,
		88% {
			transform: scale(1);
		}
		94%,
		100% {
			transform: scale(0);
		}
	}
	@keyframes proud {
		0%,
		62%,
		65%,
		68%,
		71%,
		100% {
			transform: scaleY(1);
		}
		63.5%,
		69.5% {
			transform: scaleY(0.15);
		}
	}
	.p-take .n-tile {
		animation: fall 3.8s infinite;
	}
	.p-take .n-paws {
		animation: catchp 3.8s ease-in-out infinite;
	}
	.p-take .n-all {
		animation: impact 3.8s ease-out infinite;
	}
	.p-take .n-gaze {
		animation: track 3.8s ease-in-out infinite;
	}
	.p-take .n-head {
		animation: yes 3.8s ease-in-out infinite;
	}
	.p-take .n-face {
		animation: yesface 3.8s ease-in-out infinite;
	}
	.p-take .n-eyes {
		animation: proud 3.8s linear infinite;
	}
	.n-badge {
		animation: badge 3.8s ease-out infinite;
	}
	.still * {
		animation: none !important;
	}
	.hover-only:not(:hover):not(:focus-within) * {
		animation: none !important;
	}
	:global(:is(button, a, [role='button']):is(:hover, :focus-visible)) .hover-only:not(.still) * {
		animation: revert !important;
	}
	.n-dot.d1 {
		animation-delay: 0.18s;
	}
	.n-dot.d2 {
		animation-delay: 0.36s;
	}
	.n-spark.d0 {
		animation-delay: 0.25s;
	}
	.n-spark.d1 {
		animation-delay: 0.4s;
	}
	.n-spark.d2 {
		animation-delay: 0.55s;
	}
	.n-z.d1 {
		animation-delay: 1.2s;
	}
	.n-z.d2 {
		animation-delay: 2.4s;
	}
	.f-p {
		fill: var(--primary);
	}
	.s-p {
		stroke: var(--primary);
	}
	.f-ink {
		fill: #0c1716;
	}
	.s-ink {
		stroke: #0c1716;
	}
	.f-white {
		fill: #fff;
	}
	.f-card {
		fill: var(--card);
	}
	.f-drop {
		fill: #bff3ec;
	}
	.f-glass {
		fill: rgb(255 255 255 / 0.18);
	}
</style>
