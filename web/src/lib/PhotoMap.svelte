<script>
	import { t } from './i18n.svelte.js';
	import L from 'leaflet';
	import 'leaflet/dist/leaflet.css';
	import { api } from './api.js';
	import Viewer from './Viewer.svelte';

	let { space, spaces } = $props();
	let photos = $state.raw([]);
	let shown = $state.raw([]); // photos du groupe ouvert
	let open = $state(null);
	let count = $state(null);
	let error = $state('');
	let map;
	let layer;

	async function load(fit) {
		try {
			photos = await api('GET', `/spaces/${space.id}/geo`);
			count = photos.length;
			if (fit && photos.length) map.fitBounds(L.latLngBounds(photos.map((p) => [p.lat, p.lon])), { maxZoom: 13, padding: [40, 40] });
			draw();
		} catch (e) {
			error = e.message;
		}
	}

	// Regroupe les photos proches à l'écran : une vignette et un nombre par groupe.
	function draw() {
		layer.clearLayers();
		const zoom = map.getZoom();
		const groups = new Map();
		for (const p of photos) {
			const point = map.project([p.lat, p.lon], zoom);
			const key = `${Math.floor(point.x / 80)}:${Math.floor(point.y / 80)}`;
			if (!groups.has(key)) groups.set(key, []);
			groups.get(key).push(p);
		}
		for (const group of groups.values()) {
			const first = group[0];
			const icon = L.divIcon({
				className: 'photo-pin',
				html: `<img src="/api/media/${first.id}/thumb?v=${first.v}" alt="">${group.length > 1 ? `<b>${group.length}</b>` : ''}`,
				iconSize: [56, 56]
			});
			L.marker([first.lat, first.lon], { icon, title: first.path })
				.on('click', () => {
					const bounds = L.latLngBounds(group.map((p) => [p.lat, p.lon]));
					if (group.length > 1 && zoom < 17 && !bounds.getNorthEast().equals(bounds.getSouthWest())) {
						map.fitBounds(bounds, { padding: [60, 60], maxZoom: 18 });
					} else {
						shown = group;
						open = 0;
					}
				})
				.addTo(layer);
		}
	}

	function attach(node) {
		map = L.map(node, { worldCopyJump: true }).setView([46.6, 2.4], 5);
		// Les fonds de carte viennent d'OpenStreetMap, qui exige l'en-tête « Referer » (origine seule).
		L.tileLayer('https://tile.openstreetmap.org/{z}/{x}/{y}.png', {
			maxZoom: 19,
			referrerPolicy: 'strict-origin-when-cross-origin',
			attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>'
		}).addTo(map);
		layer = L.layerGroup().addTo(map);
		map.on('zoomend', draw);
		load(true);
		return () => map.remove();
	}

	async function changed() {
		open = null;
		await new Promise((r) => setTimeout(r, 500));
		await load(false);
	}

	async function remove(item) {
		await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(item.path)}`);
		await changed();
	}
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if count === 0}<p class="muted">{t('map.none')}</p>{/if}
<div class="map" {@attach attach}></div>

{#if open !== null}
	<Viewer
		item={shown[open]}
		{space}
		{spaces}
		hasPrevious={open > 0}
		hasNext={open < shown.length - 1}
		onmove={(d) => (open = Math.min(shown.length - 1, Math.max(0, open + d)))}
		onclose={() => (open = null)}
		onremove={remove}
		onchange={changed}
	/>
{/if}

<style>
	.map {
		flex: 1;
		min-height: 16rem;
		border-radius: 12px;
		z-index: 0;
	}
	.map :global(.photo-pin img) {
		width: 56px;
		height: 56px;
		object-fit: cover;
		border: 2px solid white;
		border-radius: 8px;
		box-shadow: 0 2px 8px rgb(0 0 0 / 0.4);
	}
	.map :global(.photo-pin b) {
		position: absolute;
		top: -8px;
		right: -8px;
		padding: 0 0.4rem;
		border-radius: 999px;
		background: var(--accent);
		color: white;
		font-size: 0.75rem;
	}
</style>
