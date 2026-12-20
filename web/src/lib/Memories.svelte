<script>
	import { t } from './i18n.svelte.js';
	// Cadres « il y a N ans » : les photos prises ce jour-là les années précédentes.
	let { items, today, onopen } = $props();

	const groups = $derived.by(() => {
		const byYear = new Map();
		for (const item of items) {
			const years = today.getFullYear() - Number(item.taken.slice(0, 4));
			if (!byYear.has(years)) byYear.set(years, []);
			byYear.get(years).push(item);
		}
		return [...byYear].sort((a, b) => a[0] - b[0]);
	});
</script>

<div class="memories">
	{#each groups as [years, photos] (years)}
		<button onclick={() => onopen(photos)}>
			<img src="/api/media/{photos[0].id}/thumb?v={photos[0].v}" alt="" />
			<span>{t('memories.years_ago', { count: years })}<small>{t('memories.items', { count: photos.length })}</small></span>
		</button>
	{/each}
</div>

<style>
	.memories {
		display: flex;
		gap: 0.6rem;
		height: 100%;
		overflow-x: auto;
		scrollbar-width: thin;
		padding-bottom: 0.3rem;
	}
	button {
		position: relative;
		flex: none;
		width: clamp(7.5rem, 30vw, 11rem);
		height: 100%;
		min-height: 0;
		padding: 0;
		border: 0;
		border-radius: 12px;
		overflow: hidden;
		background: var(--line);
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		transition: transform 0.3s;
	}
	button:hover img {
		transform: scale(1.05);
	}
	span {
		position: absolute;
		inset: auto 0 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		padding: 1.6rem 0.7rem 0.55rem;
		background: linear-gradient(transparent, rgb(0 0 0 / 0.75));
		color: white;
		font-weight: 600;
	}
	small {
		font-weight: 400;
		font-size: 0.75rem;
		opacity: 0.85;
	}
</style>
