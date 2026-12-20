<script>
	import { untrack } from 'svelte';
	import { api } from './api.js';
	import { sendFiles } from './transfers.svelte.js';
	import { SvelteSet } from 'svelte/reactivity';
	import { Check, CheckSquare, ImagePlus, Play, X } from '@lucide/svelte';
	import Viewer from './Viewer.svelte';
	import PhotoActions from './PhotoActions.svelte';

	let { space, spaces, album = null } = $props();
	let selecting = $state(false);
	let actions = $state(null); // 'album' ou 'transfer'
	const selected = new SvelteSet();
	const filter = $derived(album ? `album=${album.id}` : '');
	const HEADER = 44;
	const GAP = 3;

	let months = $state([]);
	let pending = $state(0);
	let loaded = $state(false);
	let items = $state({}); // mois -> éléments
	let error = $state('');
	let width = $state(0);
	let height = $state(0);
	let scrollTop = $state(0);
	let scroller = $state(null);
	let open = $state(null); // rang de la photo affichée, toutes périodes confondues
	const fetched = new Map(); // mois -> { version, done } de la liste demandée
	let anchor = null; // rang du dernier élément coché, pour Maj+clic
	let version = 0;
	const canWrite = $derived(space.role !== 'viewer');

	const cols = $derived(Math.max(3, Math.floor(width / 170)));
	const cell = $derived(width ? (width - GAP * (cols - 1)) / cols : 0);

	// Les compteurs suffisent à placer chaque mois, donc à sauter n'importe où.
	const sections = $derived.by(() => {
		let top = 0;
		let first = 0;
		return months.map((m) => {
			const rows = Math.ceil(m.count / cols);
			const section = { ...m, top, first, height: HEADER + rows * (cell + GAP) };
			top += section.height;
			first += m.count;
			return section;
		});
	});
	const total = $derived(months.reduce((n, m) => n + m.count, 0));
	const fullHeight = $derived(sections.length ? sections.at(-1).top + sections.at(-1).height : 0);

	// Seules les lignes proches de l'écran existent dans la page.
	const visible = $derived(
		sections
			.filter((s) => s.top + s.height > scrollTop - 600 && s.top < scrollTop + height + 600)
			.map((s) => {
				const row = cell + GAP;
				const from = Math.max(0, Math.floor((scrollTop - 600 - s.top - HEADER) / row));
				const to = Math.max(from, Math.ceil((scrollTop + height + 600 - s.top - HEADER) / row));
				const cells = [];
				for (let i = from * cols; i < Math.min(s.count, to * cols); i++) cells.push(i);
				return { ...s, cells };
			})
	);

	const monthName = (m) => {
		const s = new Date(`${m}-15`).toLocaleDateString('fr-FR', { month: 'long', year: 'numeric' });
		return s[0].toUpperCase() + s.slice(1);
	};

	function loadMonth(month) {
		const known = fetched.get(month);
		if (known?.version === version) return known.done;
		const id = space.id;
		const done = api('GET', `/spaces/${id}/media?month=${month}&${filter}`).then(
			(list) => {
				if (id === space.id) items[month] = list;
			},
			(e) => {
				fetched.delete(month);
				error = e.message;
			}
		);
		fetched.set(month, { version, done });
		return done;
	}
	$effect(() => {
		for (const s of visible) loadMonth(s.month);
	});

	async function refresh() {
		const id = space.id;
		try {
			const t = await api('GET', `/spaces/${id}/timeline?${filter}`);
			if (id !== space.id) return;
			// On ne recharge les listes que si quelque chose a bougé.
			if (JSON.stringify(t.months) !== JSON.stringify(months) || pending) version++;
			months = t.months;
			pending = t.pending;
			loaded = true;
			error = '';
		} catch (e) {
			error = e.message;
		}
	}

	$effect(() => {
		space.id;
		months = [];
		items = {};
		fetched.clear();
		loaded = false;
		open = null;
		untrack(stopSelecting);
		stopped = false;
		untrack(poll);
		return () => {
			stopped = true;
			clearTimeout(timer);
		};
	});

	// Une seule vérification programmée à la fois ; rapprochée tant que des vignettes manquent.
	let timer;
	let stopped = false;
	async function poll() {
		clearTimeout(timer);
		await refresh();
		clearTimeout(timer);
		if (!stopped) timer = setTimeout(poll, pending ? 1500 : 30000);
	}

	function jump(month) {
		const s = sections.find((s) => s.month === month);
		if (s) scroller.scrollTop = s.top;
	}

	// Élément de rang i, ou undefined tant que son mois n'est pas chargé.
	function at(i) {
		const s = sections.findLast((s) => s.first <= i);
		if (!s) return;
		loadMonth(s.month);
		return items[s.month]?.[i - s.first];
	}

	async function remove(item) {
		await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(item.path)}`);
		version++;
		await refresh();
		if (open !== null && open >= total) open = total ? total - 1 : null;
		for (const s of visible) loadMonth(s.month);
	}

	function stopSelecting() {
		selecting = false;
		selected.clear();
		anchor = null;
	}

	// Après une modification : tout ce qui est affiché peut avoir changé de place.
	async function changed(closeViewer = true) {
		if (closeViewer) open = null;
		version++;
		await refresh();
		for (const s of visible) loadMonth(s.month);
	}

	async function forSelected(action) {
		try {
			await action([...selected]);
			stopSelecting();
			error = '';
		} catch (e) {
			error = e.message;
		}
		await changed();
	}

	// La corbeille travaille par chemin : on le retrouve dans les mois chargés.
	function trashSelected() {
		if (!confirm(`Mettre ${selected.size} élément(s) à la corbeille ?`)) return;
		forSelected(async (ids) => {
			const all = Object.values(items).flat();
			for (const id of ids) {
				const item = all.find((i) => i.id === id);
				if (item) await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(item.path)}`);
			}
		});
	}

	const removeFromAlbum = () => forSelected((ids) => api('DELETE', `/albums/${album.id}/items`, { media: ids }));

	function clicked(event, item, index) {
		const range = event.shiftKey && anchor !== null;
		if (!selecting && !event.shiftKey && !event.ctrlKey && !event.metaKey) return (open = index);
		if (!item) return;
		selecting = true;
		if (range) return selectRange(Math.min(anchor, index), Math.max(anchor, index));
		if (!selected.delete(item.id)) selected.add(item.id);
		anchor = index;
	}

	// Une plage peut couvrir des mois pas encore chargés.
	async function selectRange(from, to) {
		for (const s of sections.filter((s) => s.first <= to && s.first + s.count > from)) {
			await loadMonth(s.month);
			for (const item of (items[s.month] ?? []).slice(Math.max(0, from - s.first), to - s.first + 1)) selected.add(item.id);
		}
	}

	const wholeMonth = (month) => !!items[month]?.length && items[month].every((i) => selected.has(i.id));

	async function toggleMonth(month) {
		selecting = true;
		await loadMonth(month);
		const all = wholeMonth(month);
		for (const item of items[month] ?? []) {
			if (all) selected.delete(item.id);
			else selected.add(item.id);
		}
	}

	function picked(event) {
		const files = [...event.target.files];
		event.target.value = '';
		sendFiles(space.id, files.map((file) => ({ file, directory: '' })), soon);
	}

	// Le serveur relit le disque juste après un envoi : la vignette apparaît sans attendre.
	function soon() {
		if (stopped) return;
		clearTimeout(timer);
		timer = setTimeout(poll, 1200);
	}

	const duration = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
</script>

<div class="photos">
	<header>
		<h2>{album ? album.name : space.name}</h2>
		<button onclick={() => (selecting ? stopSelecting() : (selecting = true))}>{#if selecting}<X size={17} />Annuler{:else}<CheckSquare size={17} />Sélectionner{/if}</button>
		{#if canWrite && !album}
			<label class="button primary"><ImagePlus size={18} />Ajouter des photos<input type="file" multiple hidden accept="image/*,video/*,.heic,.heif" onchange={picked} /></label>
		{/if}
		{#if months.length > 1}
			<select aria-label="Aller à une date" onchange={(e) => (jump(e.target.value), (e.target.value = ''))}>
				<option value="">Aller à…</option>
				{#each months as m}<option value={m.month}>{monthName(m.month)} ({m.count})</option>{/each}
			</select>
		{/if}
	</header>
	{#if selecting}
		<div class="selection">
			<strong>{selected.size} sélectionné(s)</strong>
			<span class="muted hint">Maj+clic : toute une plage</span>
			{#if selected.size}
				{#if canWrite}<button onclick={() => (actions = 'album')}>Ajouter à un album</button>{/if}
				<button onclick={() => (actions = 'transfer')}>Copier ou déplacer…</button>
				{#if canWrite && album}<button onclick={removeFromAlbum}>Retirer de l’album</button>{/if}
				{#if canWrite}<button class="danger" onclick={trashSelected}>Corbeille</button>{/if}
			{/if}
		</div>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if loaded && !total}<p class="muted">Aucune photo pour le moment.</p>{/if}

	<div
		class="scroller"
		bind:this={scroller}
		bind:clientWidth={width}
		bind:clientHeight={height}
		onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}
		onmousedown={(e) => e.shiftKey && e.preventDefault()}
		role="presentation"
	>
		<div class="canvas" style:height="{fullHeight}px">
			{#each visible as s (s.month)}
				<h3 style:top="{s.top}px">
					<button class={{ month: true, on: wholeMonth(s.month) }} aria-pressed={wholeMonth(s.month)} title="Sélectionner tout le mois" onclick={() => toggleMonth(s.month)}>
						<span class="tick"><Check size={13} /></span>{monthName(s.month)}
					</button>
				</h3>
				{#each s.cells as i (i)}
					{const item = $derived(items[s.month]?.[i])}
					<button
						class="cell"
						style:top="{s.top + HEADER + Math.floor(i / cols) * (cell + GAP)}px"
						style:left="{(i % cols) * (cell + GAP)}px"
						style:width="{cell}px"
						style:height="{cell}px"
						aria-label={item?.path ?? 'Chargement'}
						aria-pressed={selecting ? selected.has(item?.id) : undefined}
						onclick={(e) => clicked(e, item, s.first + i)}
					>
						{#if !item || item.pending}
							<i class="skeleton"></i>
						{:else}
							{#key item.v}<img src="/api/media/{item.id}/thumb?v={item.v}" alt="" loading="lazy" onerror={(e) => (e.currentTarget.style.visibility = 'hidden')} />{/key}
							{#if item.video}<span class="length"><Play size={11} fill="white" /> {duration(item.duration)}</span>{/if}
						{/if}
					</button>
				{/each}
			{/each}
		</div>
	</div>
</div>

{#if open !== null}
	<Viewer item={at(open)} {space} {spaces} onchange={changed} hasPrevious={open > 0} hasNext={open < total - 1} onmove={(d) => (open = Math.min(total - 1, Math.max(0, open + d)))} onclose={() => (open = null)} onremove={remove} />
{/if}

{#if actions}
	<PhotoActions type={actions} ids={[...selected]} {space} {spaces} onclose={() => (actions = null)} ondone={async () => (stopSelecting(), await changed())} />
{/if}

<style>
	.photos {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
	}
	header {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
		margin-bottom: 0.8rem;
	}
	h2 {
		margin: 0 auto 0 0;
	}
	p {
		margin: 0 0 0.5rem;
	}
	.scroller {
		flex: 1;
		min-height: 12rem;
		overflow: hidden scroll;
	}
	.canvas {
		position: relative;
	}
	h3 {
		position: absolute;
		margin: 0;
		line-height: 44px;
		font-size: 1rem;
	}
	.cell {
		position: absolute;
		padding: 0;
		border: 0;
		border-radius: 8px;
		min-height: 0;
		overflow: hidden;
		background: var(--line);
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.length {
		position: absolute;
		right: 4px;
		bottom: 4px;
		padding: 0 0.35rem;
		border-radius: 4px;
		background: rgb(0 0 0 / 0.65);
		color: white;
		font-size: 0.75rem;
	}
	.month {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		border: 0;
		background: none;
		padding: 0;
		font: inherit;
	}
	.tick {
		display: grid;
		place-items: center;
		width: 1.15rem;
		height: 1.15rem;
		border: 1.5px solid var(--muted);
		border-radius: 999px;
		color: transparent;
	}
	.month.on .tick {
		background: var(--accent);
		border-color: var(--accent);
		color: var(--on-accent);
	}
	@media (hover: none) {
		.hint {
			display: none;
		}
	}
	.selection {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin-bottom: 0.6rem;
	}
	.cell[aria-pressed='true'] {
		outline: 4px solid var(--accent);
		outline-offset: -4px;
	}
	.cell[aria-pressed='true'] img {
		opacity: 0.55;
	}
</style>
