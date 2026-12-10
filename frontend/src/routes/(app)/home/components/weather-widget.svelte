<script lang="ts">
	import { createQuery } from '@tanstack/svelte-query';
	import type { Component } from 'svelte';

	import { Input } from '#lib/components/ui/input/index.js';
	import {
		MapPointIcon,
		MoonIcon,
		SunIcon,
		WeatherCloudIcon,
		WeatherCloudSunIcon,
		WeatherFogIcon,
		WeatherRainIcon,
		WeatherSnowIcon,
		WeatherStormIcon
	} from '#lib/icons/index.js';
	import { m } from '#lib/paraglide/messages.js';
	import { getLocale } from '#lib/paraglide/runtime.js';
	import type { HomeWeather } from '#lib/types/user.js';
	import { debounced } from '#lib/utils/ws.js';

	// Open-Meteo needs no account or key.
	let { weather, onChange }: { weather?: HomeWeather; onChange: (weather: HomeWeather) => void } = $props();

	type Forecast = {
		current: { temperature_2m: number; weather_code: number; is_day: number };
		daily: { time: string[]; weather_code: number[]; temperature_2m_max: number[]; temperature_2m_min: number[] };
	};
	type Place = { name: string; latitude: number; longitude: number; country?: string; admin1?: string };

	let choosing = $state(false);
	let search = $state('');
	let places = $state<Place[] | null>(null);

	const forecast = createQuery(() => ({
		queryKey: ['home', 'weather', weather?.latitude, weather?.longitude],
		queryFn: async ({ signal }): Promise<Forecast> => {
			const params = new URLSearchParams({
				latitude: String(weather!.latitude),
				longitude: String(weather!.longitude),
				current: 'temperature_2m,weather_code,is_day',
				daily: 'weather_code,temperature_2m_max,temperature_2m_min',
				timezone: 'auto',
				forecast_days: '4'
			});
			const response = await fetch(`https://api.open-meteo.com/v1/forecast?${params}`, { signal });
			if (!response.ok) throw new Error(response.statusText);
			return response.json();
		},
		enabled: !!weather,
		staleTime: 10 * 60 * 1000,
		refetchInterval: 15 * 60 * 1000
	}));

	const findPlaces = debounced(async (text: string) => {
		if (text.trim().length < 2) {
			places = null;
			return;
		}
		const params = new URLSearchParams({ name: text.trim(), count: '5', language: getLocale(), format: 'json' });
		try {
			const response = await fetch(`https://geocoding-api.open-meteo.com/v1/search?${params}`);
			places = response.ok ? (((await response.json()) as { results?: Place[] }).results ?? []) : [];
		} catch {
			places = [];
		}
	}, 350);

	function pick(place: Place) {
		onChange({ name: place.name, latitude: place.latitude, longitude: place.longitude });
		choosing = false;
		search = '';
		places = null;
	}

	/** WMO weather codes, as used by Open-Meteo. */
	function icon(code: number, day = true): Component {
		if (code === 0) return day ? SunIcon : MoonIcon;
		if (code <= 2) return WeatherCloudSunIcon;
		if (code === 3) return WeatherCloudIcon;
		if (code <= 48) return WeatherFogIcon;
		if (code <= 67 || (code >= 80 && code <= 82)) return WeatherRainIcon;
		if (code <= 77 || code === 85 || code === 86) return WeatherSnowIcon;
		return WeatherStormIcon;
	}

	const dayName = (date: string) =>
		new Intl.DateTimeFormat(getLocale(), { weekday: 'short' }).format(new Date(`${date}T12:00:00`)).replace('.', '');
</script>

{#if !weather || choosing}
	<div class="flex h-full flex-col gap-2">
		<div class="flex items-center gap-2 text-sm font-medium">
			<MapPointIcon class="size-4 text-primary" />
			{m.home_weather_choose()}
		</div>
		<Input
			value={search}
			oninput={(event) => {
				search = event.currentTarget.value;
				findPlaces(search);
			}}
			placeholder={m.home_weather_search_placeholder()}
			aria-label={m.home_weather_choose()}
		/>
		{#if places?.length === 0}
			<p class="text-xs text-muted-foreground">{m.home_weather_no_result()}</p>
		{/if}
		<ul class="flex flex-col gap-0.5">
			{#each places ?? [] as place (`${place.latitude},${place.longitude}`)}
				<li>
					<button
						type="button"
						class="w-full truncate rounded-md px-2 py-1 text-left text-sm hover:bg-accent/50"
						onclick={() => pick(place)}
					>
						{place.name}
						<span class="text-xs text-muted-foreground">{[place.admin1, place.country].filter(Boolean).join(', ')}</span>
					</button>
				</li>
			{/each}
		</ul>
	</div>
{:else if forecast.data}
	{@const now = forecast.data.current}
	{@const CurrentIcon = icon(now.weather_code, now.is_day === 1)}
	<div class="flex h-full flex-col justify-between gap-3">
		<div class="flex items-center gap-3">
			<CurrentIcon class="size-12 text-primary" />
			<div class="min-w-0">
				<div class="text-4xl font-semibold tabular-nums">{Math.round(now.temperature_2m)}°</div>
				<button
					type="button"
					class="max-w-full truncate text-sm text-muted-foreground hover:text-foreground"
					title={m.home_weather_change()}
					onclick={() => (choosing = true)}
				>
					{weather.name}
				</button>
			</div>
		</div>
		<div class="grid grid-cols-3 gap-1 text-center text-xs">
			{#each forecast.data.daily.time.slice(1, 4) as date, index (date)}
				{@const DayIcon = icon(forecast.data.daily.weather_code[index + 1] ?? 0)}
				<div class="flex flex-col items-center gap-0.5 rounded-lg bg-muted/30 py-1.5">
					<span class="text-muted-foreground first-letter:uppercase">{dayName(date)}</span>
					<DayIcon class="size-4" />
					<span class="tabular-nums">
						{Math.round(forecast.data.daily.temperature_2m_max[index + 1] ?? 0)}°
						<span class="text-muted-foreground">{Math.round(forecast.data.daily.temperature_2m_min[index + 1] ?? 0)}°</span>
					</span>
				</div>
			{/each}
		</div>
	</div>
{:else if forecast.isError}
	<div class="flex h-full flex-col justify-center gap-1 text-sm text-muted-foreground">
		{m.home_weather_unavailable()}
		<button type="button" class="self-start text-xs text-primary hover:underline" onclick={() => (choosing = true)}>
			{m.home_weather_change()}
		</button>
	</div>
{:else}
	<div class="h-full animate-pulse rounded-lg bg-muted/30"></div>
{/if}
