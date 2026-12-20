<script>
	import { api, upload } from './api.js';
	import { SvelteSet } from 'svelte/reactivity';
	import { CheckSquare, ImagePlus, Play, RefreshCw, X } from '@lucide/svelte';
	import Viewer from './Viewer.svelte';
	import PhotoActions from './PhotoActions.svelte';

	let { space, spaces, admin, album = null } = $props();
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
	let transfers = $state({ total: 0, done: 0, errors: [] });
	const fetched = new Map(); // mois -> version de la liste chargée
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

	async function loadMonth(month) {
		if (fetched.get(month) === version) return;
		fetched.set(month, version);
		const id = space.id;
		try {
			const list = await api('GET', `/spaces/${id}/media?month=${month}&${filter}`);
			if (id === space.id) items[month] = list;
		} catch (e) {
			fetched.delete(month);
			error = e.message;
		}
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
		let timer;
		let stopped = false;
		const poll = async () => {
			await refresh();
			if (!stopped) timer = setTimeout(poll, pending ? 3000 : 30000);
		};
		poll();
		return () => {
			stopped = true;
			clearTimeout(timer);
		};
	});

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

	function clicked(item, index) {
		if (!selecting) open = index;
		else if (item && !selected.delete(item.id)) selected.add(item.id);
	}

	async function picked(event) {
		const files = [...event.target.files];
		event.target.value = '';
		const id = space.id;
		transfers.total += files.length;
		for (const file of files) {
			try {
				await upload(id, '', file, () => {});
				transfers.done++;
			} catch (e) {
				transfers.errors.push(`${file.name} : ${e.message}`);
				transfers.done++;
			}
		}
		await new Promise((r) => setTimeout(r, 3000)); // le temps du rescan
		await refresh();
	}

	async function rescan() {
		await api('POST', '/rescan');
		setTimeout(refresh, 3000);
	}

	const busy = $derived(transfers.done < transfers.total);
	const duration = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, '0')}`;
</script>

<svelte:window onbeforeunload={(e) => busy && e.preventDefault()} />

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
		{#if admin && !album}<button onclick={rescan}><RefreshCw size={17} />Rescanner</button>{/if}
	</header>
	{#if selecting}
		<div class="selection">
			<strong>{selected.size} sélectionné(s)</strong>
			{#if selected.size}
				{#if canWrite}<button onclick={() => (actions = 'album')}>Ajouter à un album</button>{/if}
				<button onclick={() => (actions = 'transfer')}>Vers une photothèque…</button>
				{#if canWrite && album}<button onclick={removeFromAlbum}>Retirer de l’album</button>{/if}
				{#if canWrite}<button class="danger" onclick={trashSelected}>Corbeille</button>{/if}
			{/if}
		</div>
	{/if}
	{#if busy}<p class="muted">Envoi {transfers.done + 1} sur {transfers.total}… Gardez cette page ouverte.</p>{/if}
	{#each transfers.errors as message}<p class="error">{message}</p>{/each}
	{#if pending}<p class="muted">{pending} élément(s) en cours de traitement…</p>{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if loaded && !total && !pending}<p class="muted">Aucune photo pour le moment.</p>{/if}

	<div
		class="scroller"
		bind:this={scroller}
		bind:clientWidth={width}
		bind:clientHeight={height}
		onscroll={(e) => (scrollTop = e.currentTarget.scrollTop)}
	>
		<div class="canvas" style:height="{fullHeight}px">
			{#each visible as s (s.month)}
				<h3 style:top="{s.top}px">{monthName(s.month)}</h3>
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
						onclick={() => clicked(item, s.first + i)}
					>
						{#if item}
							<img src="/api/media/{item.id}/thumb?v={item.v}" alt="" loading="lazy" onerror={(e) => (e.currentTarget.style.visibility = 'hidden')} />
							{#if item.video}<span><Play size={11} fill="white" /> {duration(item.duration)}</span>{/if}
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
		overflow-y: scroll;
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
	span {
		position: absolute;
		right: 4px;
		bottom: 4px;
		padding: 0 0.35rem;
		border-radius: 4px;
		background: rgb(0 0 0 / 0.65);
		color: white;
		font-size: 0.75rem;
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
