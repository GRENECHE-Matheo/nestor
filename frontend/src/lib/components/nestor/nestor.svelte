<script lang="ts" module>
	/** What Nestor is doing: each pose has its own small animation. */
	export type NestorPose = 'idle' | 'work' | 'search' | 'happy' | 'oops' | 'sleep' | 'wave' | 'take';

	/** The numbers his face is drawn from, so one expression turns into another. */
	type Face = {
		/** 0: round eyes; 1: a closed line, bent by `ends` and `curve`. */
		shut: number;
		ends: number;
		curve: number;
		y: number;
		r: number;
		brows: number;
		/** The eye behind the magnifying glass looks bigger. */
		lens: number;
		mouth: number[];
	};
	type Prop = 'arm' | 'bubble' | 'lens' | 'spark' | 'drop' | 'dream' | 'tile' | 'paws';
	type Portrait = { svg: SVGSVGElement; box: DOMRect; parts: string[]; face: Face };

	const HEAD = 'M50 20C72 20 92 31 92 49C93 61 87 69 80 73C70 76 30 76 20 73C13 69 7 61 8 49C8 31 28 20 50 20Z';
	const TORSO = 'M20 73C17 82 11 91 5 100L95 100C89 91 83 82 80 73L76 62L24 62Z';
	const NOSE = 'M39 54C39 49.5 61 49.5 61 54C61 58.5 54.5 61.5 50 61.5C45.5 61.5 39 58.5 39 54Z';
	const COLLAR = 'M27 75C38 83 62 83 73 75';
	const SPARK = 'M0 -5L1.3 -1.3L5 0L1.3 1.3L0 5L-1.3 1.3L-5 0L-1.3 -1.3Z';
	// Same commands in the same order, so only the numbers change from one mouth to the other.
	const MOUTHS = {
		calm: 'M50 61L50 65.5M50 65.5C48 69.5 43 70.5 40 67.5M50 65.5C52 69.5 57 70.5 60 67.5',
		smile: 'M50 61L50 64M50 70.5C47 70.5 44 69 41 66M50 70.5C53 70.5 56 69 59 66',
		wavy: 'M50 61L50 65M50 69C47.333 67 44.667 67 42 69M50 69C52.667 71 55.333 71 58 69'
	};
	const DOTS = [
		[33, 60],
		[30, 64.5],
		[35, 65.5],
		[67, 60],
		[70, 64.5],
		[65, 65.5]
	] as const;

	const numbers = (path: string) => Array.from(path.matchAll(/-?[\d.]+/g), ([n]) => Number(n));
	const CALM: Face = { shut: 0, ends: 44, curve: 44, y: 43, r: 4.6, brows: 0, lens: 0, mouth: numbers(MOUTHS.calm) };
	const HAPPY: Face = { ...CALM, shut: 1, ends: 45.5, curve: 38.5, mouth: numbers(MOUTHS.smile) };
	const FACES: Record<NestorPose, Face> = {
		idle: CALM,
		work: CALM,
		take: CALM,
		search: { ...CALM, lens: 1 },
		happy: HAPPY,
		wave: HAPPY,
		sleep: { ...CALM, shut: 1, ends: 42.5, curve: 47.5 },
		oops: { ...CALM, y: 44, r: 4, brows: 1, mouth: numbers(MOUTHS.wavy) }
	};

	/** How each object comes in and leaves: `away` goes from 1 to 0. */
	const ENTRANCES: Record<Prop, (away: number) => string> = {
		arm: (away) => `rotate(${150 * away}deg)`,
		lens: (away) => `translate(${46 * away}px, ${86 * away}px) rotate(${60 * away}deg)`,
		paws: (away) => `translateY(${18 * away}px)`,
		tile: (away) => `scale(${1 - 0.5 * away})`,
		bubble: (away) => `scale(${1 - away})`,
		spark: (away) => `scale(${1 - away})`,
		drop: (away) => `translateY(${4 * away}px)`,
		dream: (away) => `translateY(${-6 * away}px)`
	};
	const FADING = new Set<Prop>(['tile', 'drop', 'dream']);

	const MOVING_PARTS = '.n-all, .n-torso, .n-ride, .n-head, .n-face, .n-gaze, .n-snout, .n-cheeks, .n-ear-l, .n-ear-r';
	const CHANGE = 340;
	const GLIDE = { duration: 440, easing: 'cubic-bezier(0.35, 0, 0.2, 1)' };
	/** Nestor only walks over to his next place when it is close by. */
	const NEARBY = 360;

	const moving = (svg: SVGSVGElement) => [...svg.querySelectorAll<SVGGElement>(MOVING_PARTS)];
	const gestures = (svg: SVGSVGElement) => moving(svg).map((part) => getComputedStyle(part).transform);
	const mix = (from: number, to: number, t: number) => from + (to - from) * t;

	/** The Nestors on screen: when one replaces another, he carries on from where the other stood. */
	const onScreen = new Set<() => Portrait>();
	const replaced = new WeakSet<SVGSVGElement>();
</script>

<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { cubicInOut, cubicOut } from 'svelte/easing';
	import { prefersReducedMotion, Tween } from 'svelte/motion';

	import userStore from '#lib/stores/user-store.svelte.js';

	/**
	 * Nestor, the otter of the logo, drawn as a character. There is only one of him: a new pose bends his face and blends
	 * his gestures instead of swapping drawings. He stands still when the user prefers less motion, turned animations
	 * off, or when off-screen / hidden so idle pages use zero GPU.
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

	let svgEl = $state<SVGSVGElement | null>(null);
	let visible = $state(true);
	let pageHidden = $state(false);
	let hovered = $state(false);

	const frozen = $derived(
		animate === false ||
			prefersReducedMotion.current ||
			userStore.current?.preferences?.animationsEnabled === false ||
			pageHidden ||
			!visible
	);
	const still = $derived(frozen || (animate === 'hover' && !hovered));

	// svelte-ignore state_referenced_locally
	const face = new Tween(FACES[pose], { easing: cubicInOut });
	let blends: Animation[] = [];
	let before: string[] | undefined;

	const eyes = $derived.by(() => {
		const { shut, ends, curve, y, r, lens } = face.current;
		// A round eye flattens into a line, then the line bends.
		const flat = Math.min(1, shut * 2);
		const bend = Math.max(0, shut * 2 - 1);
		const open = mix(1, 1.4 / r, flat);
		const wide = mix(3.2, 5, bend);
		return {
			bend,
			line: [35, 65]
				.map((x) => {
					const end = mix(44, ends, bend);
					return `M${x - wide} ${end}Q${x} ${mix(44, curve, bend)} ${x + wide} ${end}`;
				})
				.join(''),
			round: [35, 65].map((x, right) => {
				const big = 1 + 0.42 * lens * right * (1 - flat);
				return { x, y: mix(y, 44, flat), big, open, rx: mix(r, 4.6, flat) * big, ry: mix(r, 1.4, flat) * big };
			})
		};
	});
	const brows = $derived.by(() => {
		const { brows: shown } = face.current;
		const long = mix(0.25, 1, shown);
		const y = 39.25 - 4 * shown;
		const [out, rise] = [5 * long, 1.75 * long];
		return {
			width: 2.4 * shown,
			path: `M${34 - out} ${y + rise}L${34 + out} ${y - rise}M${66 + out} ${y + rise}L${66 - out} ${y - rise}`
		};
	});
	const mouth = $derived.by(() => {
		const rest = [...face.current.mouth];
		return MOUTHS.calm.replace(/-?[\d.]+/g, () => String(rest.shift()));
	});

	/** Blends the gestures of before into the ones that just started. */
	function glide(from: string[]) {
		for (const blend of blends) blend.cancel();
		blends = [];
		if (frozen || !svgEl) return;
		moving(svgEl).forEach((part, i) => {
			const now = new DOMMatrix(getComputedStyle(part).transform);
			const gap = now.inverse().multiply(new DOMMatrix(from[i]));
			if (!gap.isIdentity) blends.push(part.animate({ transform: [String(gap), 'none'] }, { ...GLIDE, composite: 'add' }));
		});
	}

	/** Turns his face into the one of the pose; he blinks and gathers himself a little on the way. */
	function change(from: Face) {
		const to = FACES[pose];
		void face.set(to, { duration: frozen ? 0 : CHANGE });
		if (frozen || !svgEl) return;
		const add = (selector: string, transform: string[], offset: number[], duration: number) => {
			const part = svgEl?.querySelector(selector);
			if (part) blends.push(part.animate({ transform, offset }, { duration, easing: 'ease-in-out', composite: 'add' }));
		};
		add('.n-all', ['none', 'scale(1.03, 0.95)', 'scale(0.985, 1.022)', 'none'], [0, 0.34, 0.68, 1], 560);
		if (!from.shut && !to.shut) add('.n-eyes', ['none', 'scaleY(0.24)', 'none'], [0, 0.5, 1], CHANGE);
	}

	function prop(_node: Element, kind: Prop) {
		return {
			duration: frozen ? 0 : CHANGE,
			easing: cubicOut,
			css: (here: number, away: number) => `transform: ${ENTRANCES[kind](away)}; opacity: ${FADING.has(kind) ? here : 1};`
		};
	}

	/** Another Nestor just left the place next door: this is still him, he only moves over. */
	function carryOn(svg: SVGSVGElement, last: Portrait) {
		replaced.add(last.svg);
		const box = svg.getBoundingClientRect();
		void face.set(last.face, { duration: 0 });
		glide(last.parts);
		change(last.face);
		svg.animate(
			{
				transformOrigin: ['0 0', '0 0'],
				transform: [`translate(${last.box.x - box.x}px, ${last.box.y - box.y}px) scale(${last.box.width / box.width})`, 'none']
			},
			GLIDE
		);
		for (const object of svg.querySelectorAll<SVGGElement>('[data-prop]')) {
			const entrance = ENTRANCES[object.dataset['prop'] as Prop];
			object.animate({ transform: [entrance(1), entrance(0)], opacity: [0, 1] }, GLIDE);
		}
	}

	const middle = (box: DOMRect) => [box.x + box.width / 2, box.y + box.height / 2] as const;
	function nearby(a: DOMRect, b: DOMRect) {
		const [[ax, ay], [bx, by]] = [middle(a), middle(b)];
		return a.width > 0 && b.width > 0 && Math.hypot(ax - bx, ay - by) < NEARBY;
	}

	// Taken before this one is drawn, while the previous one is still there.
	let neighbours = Array.from(onScreen, (portrait) => portrait());

	onMount(() => {
		pageHidden = document.hidden;
		const svg = svgEl;
		if (!svg) return;
		const portrait = () => ({
			svg,
			box: svg.getBoundingClientRect(),
			parts: gestures(svg),
			face: face.current
		});
		const last = neighbours.find(
			(other) => !other.svg.isConnected && !replaced.has(other.svg) && nearby(other.box, svg.getBoundingClientRect())
		);
		neighbours = [];
		if (last && !frozen) carryOn(svg, last);
		onScreen.add(portrait);

		const onVisibility = () => {
			pageHidden = document.hidden;
		};
		document.addEventListener('visibilitychange', onVisibility);
		const observer = new IntersectionObserver((entries) => {
			visible = entries.some((entry) => entry.isIntersecting);
		});
		observer.observe(svg);
		return () => {
			onScreen.delete(portrait);
			document.removeEventListener('visibilitychange', onVisibility);
			observer.disconnect();
		};
	});

	$effect(() => {
		if (animate !== 'hover' || !svgEl) return;
		// The whole button or link wakes him up, not only his own drawing.
		const trigger = svgEl.closest('button, a, [role="button"]') ?? svgEl;
		const controller = new AbortController();
		const listen = (event: string, awake: () => boolean) =>
			trigger.addEventListener(event, () => (hovered = awake()), { signal: controller.signal });
		listen('pointerenter', () => true);
		listen('pointerleave', () => trigger.matches(':focus-visible'));
		listen('focusin', () => trigger.matches(':focus-visible'));
		listen('focusout', () => trigger.matches(':hover'));
		return () => controller.abort();
	});

	let drawn: NestorPose | undefined;
	$effect.pre(() => {
		void pose;
		void still;
		before = untrack(() => (svgEl && !frozen ? gestures(svgEl) : undefined));
	});
	$effect(() => {
		const now = pose;
		void still;
		untrack(() => {
			if (before) glide(before);
			if (drawn && drawn !== now) change(face.current);
			drawn = now;
		});
	});
</script>

<svg
	bind:this={svgEl}
	class="nestor p-{pose} {className}"
	class:still
	viewBox="-14 -18 128 122"
	width={size}
	height={Math.round((size * 122) / 128)}
	role={label ? 'img' : undefined}
	aria-label={label}
	aria-hidden={label ? undefined : 'true'}
>
	<g class="n-all">
		{#if pose === 'wave'}
			<g data-prop="arm" transition:prop={'arm'}>
				<g class="n-arm">
					<path class="s-p" d="M83 88Q95 78 99 60" fill="none" stroke-width="9" stroke-linecap="round" />
					<g class="n-hand"><circle class="f-p" cx="100" cy="55" r="7.5" /></g>
				</g>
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
							{#if eyes.bend > 0}
								<path class="s-ink" d={eyes.line} fill="none" stroke-width="2.8" stroke-linecap="round" />
							{:else}
								{#each eyes.round as eye (eye.x)}
									<rect
										class="f-ink"
										x={eye.x - eye.rx}
										y={eye.y - eye.ry}
										width={eye.rx * 2}
										height={eye.ry * 2}
										rx={Math.min(eye.rx, eye.ry)}
									/>
									<ellipse
										class="f-white"
										cx={eye.x + 1.6 * eye.big}
										cy={eye.y - 1.7 * eye.open * eye.big}
										rx={1.3 * eye.big}
										ry={1.3 * eye.open * eye.big}
										opacity={Math.max(0, 1.44 * eye.open - 0.54)}
									/>
								{/each}
							{/if}
						</g>
						{#if brows.width > 0}
							<path class="s-ink" d={brows.path} fill="none" stroke-width={brows.width} stroke-linecap="round" />
						{/if}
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
		<g data-prop="bubble" transition:prop={'bubble'}>
			<g class="n-bubble">
				<rect class="f-card s-p" x="68" y="-15" width="40" height="19" rx="9.5" stroke-width="2.2" />
				<circle class="f-p" cx="70" cy="9" r="2.2" />
				<circle class="n-dot f-p" cx="79" cy="-5.5" r="2.7" />
				<circle class="n-dot d1 f-p" cx="88" cy="-5.5" r="2.7" />
				<circle class="n-dot d2 f-p" cx="97" cy="-5.5" r="2.7" />
			</g>
		</g>
	{:else if pose === 'search'}
		<g data-prop="lens" transition:prop={'lens'}>
			<g class="n-lens">
				<path class="s-ink" d="M72.5 50.5L87 65" stroke-width="9" stroke-linecap="round" />
				<path class="s-p" d="M72.5 50.5L87 65" stroke-width="5.5" stroke-linecap="round" />
				<circle class="f-glass s-ink" cx="65" cy="43" r="10.5" stroke-width="5.5" />
				<circle class="s-p" cx="65" cy="43" r="10.5" fill="none" stroke-width="2.4" />
			</g>
		</g>
	{:else if pose === 'happy'}
		<g data-prop="spark" transition:prop={'spark'}>
			<g transform="translate(2 22)"><path class="n-spark d0 f-p" d={SPARK} /></g>
			<g transform="translate(96 12) scale(1.2)"><path class="n-spark d1 f-p" d={SPARK} /></g>
			<g transform="translate(107 38) scale(.8)"><path class="n-spark d2 f-p" d={SPARK} /></g>
		</g>
	{:else if pose === 'oops'}
		<g data-prop="drop" transition:prop={'drop'}>
			<path class="n-drop f-drop s-ink" d="M90 18C93 23 94 26 90 28C86 26 87 23 90 18Z" stroke-width="1.4" />
		</g>
	{:else if pose === 'sleep'}
		<g data-prop="dream" transition:prop={'dream'}>
			<text class="n-z f-p" x="80" y="14" font-size="10" font-weight="700">z</text>
			<text class="n-z d1 f-p" x="88" y="4" font-size="12" font-weight="700">z</text>
			<text class="n-z d2 f-p" x="97" y="-6" font-size="14" font-weight="700">z</text>
		</g>
	{:else if pose === 'take'}
		<g data-prop="tile" transition:prop={'tile'}>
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
		</g>
		<g data-prop="paws" transition:prop={'paws'}>
			<g class="n-paws">
				<ellipse class="f-p s-ink" cx="37" cy="93" rx="7" ry="5" stroke-width="1.8" />
				<ellipse class="f-p s-ink" cx="63" cy="93" rx="7" ry="5" stroke-width="1.8" />
			</g>
		</g>
	{/if}
</svg>

<style>
	/* His hand may wave past the drawing; what comes up from below stays hidden until then. */
	.nestor {
		overflow: visible;
		clip-path: inset(-30% -30% 3.3%);
	}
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
	.n-arm,
	[data-prop='arm'] {
		transform-origin: 83px 88px;
	}
	.n-arm {
		transform: rotate(8deg);
	}
	.n-hand {
		transform-origin: 99px 60px;
	}
	.n-lens,
	[data-prop='lens'] {
		transform-origin: 65px 43px;
	}
	[data-prop='bubble'] {
		transform-origin: 70px 9px;
	}
	[data-prop='spark'] {
		transform-origin: 50px 30px;
	}
	[data-prop='tile'] {
		transform-origin: 50px 82px;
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
		animation: blink 5.5s linear 1s infinite;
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
		animation: dot 1.3s ease-in-out infinite backwards;
	}
	.n-bubble {
		animation: ride 2.4s ease-in-out infinite;
	}
	/* The glass stays over one eye and follows it. */
	@keyframes lens {
		0%,
		8%,
		100% {
			transform: translate(4px, 0) rotate(0);
		}
		30% {
			transform: translate(-0.8px, -1px) rotate(-5deg);
		}
		50%,
		58% {
			transform: translate(-4px, 0) rotate(0);
		}
		80% {
			transform: translate(0.8px, -1px) rotate(4deg);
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
	.n-lens {
		animation: lens 3.4s ease-in-out 0.2s infinite backwards;
	}
	.p-search .n-gaze {
		animation: seek 3.4s ease-in-out 0.15s infinite backwards;
	}
	.p-search .n-head {
		animation: lean 3.4s ease-in-out 0.3s infinite backwards;
	}
	.p-search .n-face {
		animation: seekface 3.4s ease-in-out 0.25s infinite backwards;
	}
	.p-search .n-snout {
		animation: seeksnout 3.4s ease-in-out 0.25s infinite backwards;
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
		animation: twinkle 1.9s ease-in-out infinite backwards;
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
		animation: zz 3.6s ease-out infinite backwards;
	}
	/* The hand stays beside the head, never behind it. */
	@keyframes wave {
		0%,
		8% {
			transform: rotate(8deg);
		}
		18% {
			transform: rotate(0);
		}
		28% {
			transform: rotate(22deg);
		}
		38% {
			transform: rotate(1deg);
		}
		48% {
			transform: rotate(19deg);
		}
		58%,
		100% {
			transform: rotate(8deg);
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
	.n-arm {
		animation: wave 2.6s ease-in-out infinite;
	}
	.n-hand {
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
	.n-tile {
		animation: fall 3.8s infinite;
	}
	.n-paws {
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
