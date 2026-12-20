<script>
	import { t, i18n } from './i18n.svelte.js';
	// Frise des années à droite de la chronologie : cliquer ou glisser pour s'y rendre.
	// marks : { month: 'AAAA-MM', top } dans l'ordre d'affichage ; position : défilement actuel.
	let { marks, full, view, position, onjump } = $props();
	let height = $state(0);
	let hover = $state(null); // hauteur survolée, en pixels
	let dragging = false;

	const range = $derived(Math.max(1, full - view));
	const at = (y) => (height ? (y / height) * range : 0);
	const y = (top) => Math.min(height, (top / range) * height);
	const monthAt = (top) => (marks.findLast((m) => m.top <= top + 1) ?? marks[0])?.month;
	const label = (month) => new Date(`${month}-15`).toLocaleDateString(i18n.locale, { month: 'short', year: 'numeric' });

	// Une année n'est écrite que si la précédente est assez haut.
	const years = $derived.by(() => {
		const out = [];
		let last = -Infinity;
		for (const [i, m] of marks.entries()) {
			const year = m.month.slice(0, 4);
			if (i && marks[i - 1].month.startsWith(year)) continue;
			const place = Math.min(y(m.top), height - 18);
			if (place - last < 18) continue;
			out.push({ year, place });
			last = place;
		}
		return out;
	});

	function move(event) {
		const box = event.currentTarget.getBoundingClientRect();
		hover = Math.max(0, Math.min(box.height, event.clientY - box.top));
		if (dragging) onjump(at(hover));
	}

	function down(event) {
		if (!marks.length) return;
		dragging = true;
		event.currentTarget.setPointerCapture(event.pointerId);
		event.preventDefault();
		move(event);
		onjump(at(hover));
	}

	function up(event) {
		dragging = false;
		if (event.pointerType !== 'mouse') hover = null;
	}

	// Au clavier : un mois plus tôt ou plus tard.
	function key(event) {
		const step = event.key === 'ArrowDown' ? 1 : event.key === 'ArrowUp' ? -1 : 0;
		if (!step || !marks.length) return;
		event.preventDefault();
		const i = marks.findIndex((m) => m.month === monthAt(position));
		const next = marks[Math.max(0, Math.min(marks.length - 1, i + step))];
		onjump(next.top);
	}
</script>

<div
	class={{ scrubber: true, empty: !marks.length }}
	role="slider"
	tabindex="0"
	aria-label={t('photos.go_to_date')}
	aria-orientation="vertical"
	aria-valuemin="0"
	aria-valuemax="100"
	aria-valuenow={Math.round((position / range) * 100)}
	aria-valuetext={marks.length ? label(monthAt(position)) : ''}
	bind:clientHeight={height}
	onpointerdown={down}
	onpointermove={move}
	onpointerup={up}
	onpointercancel={up}
	onpointerleave={() => !dragging && (hover = null)}
	onkeydown={key}
>
	{#each marks as m (m.month)}<i style:top="{y(m.top)}px"></i>{/each}
	{#each years as item (item.year)}<span style:top="{item.place}px">{item.year}</span>{/each}
	<b style:top="{y(position)}px"></b>
	{#if hover !== null && marks.length}<output style:top="{Math.max(12, Math.min(height - 12, hover))}px">{label(monthAt(at(hover)))}</output>{/if}
</div>

<style>
	.scrubber {
		position: relative;
		flex: none;
		width: 3rem;
		cursor: pointer;
		touch-action: none;
		user-select: none;
	}
	.empty {
		visibility: hidden;
	}
	span {
		position: absolute;
		right: 0.2rem;
		font-size: 0.75rem;
		line-height: 18px;
		color: var(--muted);
		pointer-events: none;
	}
	i {
		position: absolute;
		left: 0.15rem;
		width: 4px;
		height: 4px;
		border-radius: 999px;
		background: var(--muted);
		opacity: 0.45;
		pointer-events: none;
	}
	b {
		position: absolute;
		left: 0;
		right: 0;
		height: 2px;
		background: var(--accent);
		pointer-events: none;
	}
	output {
		position: absolute;
		right: 100%;
		translate: 0 -50%;
		white-space: nowrap;
		padding: 0.2rem 0.6rem;
		border-radius: 8px;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.8rem;
		font-weight: 600;
		z-index: 2;
		pointer-events: none;
	}
</style>
