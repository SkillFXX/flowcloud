<script>
	import { t, i18n, spaceName } from './i18n.svelte.js';
	import { untrack } from 'svelte';
	import { api } from './api.js';
	import { sendFiles } from './transfers.svelte.js';
	import { SvelteSet } from 'svelte/reactivity';
	import { Check, CheckSquare, ImagePlus, Play, X } from '@lucide/svelte';
	import Viewer from './Viewer.svelte';
	import PhotoActions from './PhotoActions.svelte';
	import Memories from './Memories.svelte';
	import Scrubber from './Scrubber.svelte';
	import { busy, primary } from './keys.js';

	let { space, spaces, album = null } = $props();
	let selecting = $state(false);
	let actions = $state(null); // 'album' ou 'transfer'
	const selected = new SvelteSet();
	const filter = $derived(album ? `album=${album.id}` : '');
	const MONTH = 46; // titre d'un mois
	const HEADER = 34; // titre d'un jour
	const GAP = 3;

	let days = $state([]);
	let memories = $state.raw([]);
	let memory = $state(null); // { photos, index } du souvenir ouvert
	const today = new Date();
	const todayKey = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, '0')}-${String(today.getDate()).padStart(2, '0')}`;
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

	// Les compteurs suffisent à placer chaque jour, donc à sauter n'importe où. Les petites journées
	// d'un même mois partagent une ligne.
	const memoryHeight = $derived(memories.length ? (width < 500 ? 150 : 200) : 0);
	const layout = $derived.by(() => {
		const row = cell + GAP;
		const sections = [];
		const months = [];
		let top = memoryHeight ? memoryHeight + 8 : 0;
		let bottom = top;
		let col = 0;
		let first = 0;
		for (const d of days) {
			const month = d.day.slice(0, 7);
			if (month !== months.at(-1)?.month) {
				months.push({ month, top: bottom, first, count: 0 });
				top = bottom + MONTH;
				col = 0;
			} else if (col === 0 || col + d.count > cols) {
				top = bottom;
				col = 0;
			}
			const rows = Math.ceil(d.count / cols);
			sections.push({ ...d, month, top, col, first, height: HEADER + rows * row });
			months.at(-1).count += d.count;
			bottom = Math.max(bottom, top + HEADER + rows * row);
			// Une journée de plusieurs lignes ne partage pas la sienne.
			col = d.count < cols ? col + d.count : cols;
			first += d.count;
		}
		return { sections, months, height: bottom };
	});
	const sections = $derived(layout.sections);
	const marks = $derived(layout.months);
	const total = $derived(days.reduce((n, d) => n + d.count, 0));
	const fullHeight = $derived(layout.height);
	const monthStart = $derived(new Map(marks.map((m) => [m.month, m.first])));

	const near = (top, height_) => top + height_ > scrollTop - 600 && top < scrollTop + height + 600;

	// Seules les lignes proches de l'écran existent dans la page.
	const visible = $derived(
		sections
			.filter((s) => near(s.top, s.height))
			.map((s) => {
				const row = cell + GAP;
				const from = Math.max(0, Math.floor((scrollTop - 600 - s.top - HEADER) / row));
				const to = Math.max(from, Math.ceil((scrollTop + height + 600 - s.top - HEADER) / row));
				const cells = [];
				for (let i = from * cols; i < Math.min(s.count, to * cols); i++) cells.push(i);
				return { ...s, cells };
			})
	);
	const visibleMonths = $derived(marks.filter((m) => near(m.top, MONTH)));

	// La liste d'un mois est découpée par jour.
	const itemAt = (s, i) => items[s.month]?.[s.first - monthStart.get(s.month) + i];
	const dayItems = (s) => (items[s.month] ?? []).slice(s.first - monthStart.get(s.month), s.first - monthStart.get(s.month) + s.count);

	const dayName = (d) => {
		const date = new Date(`${d}T12:00`);
		const s = date.toLocaleDateString(i18n.locale, {
			weekday: 'short', day: 'numeric', month: 'short', ...(date.getFullYear() !== today.getFullYear() && { year: 'numeric' })
		});
		return s[0].toUpperCase() + s.slice(1);
	};

	const monthName = (m) => {
		const s = new Date(`${m}-15`).toLocaleDateString(i18n.locale, { month: 'long', year: 'numeric' });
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
			const tl = await api('GET', `/spaces/${id}/timeline?${filter}`);
			if (id !== space.id) return;
			// On ne recharge les listes que si quelque chose a bougé.
			const changed_ = JSON.stringify(tl.days) !== JSON.stringify(days) || pending;
			if (changed_) version++;
			days = tl.days;
			if (!album && (changed_ || !loaded)) {
				memories = await api('GET', `/spaces/${id}/memories?date=${todayKey}`);
				if (id !== space.id) return;
			}
			pending = tl.pending;
			loaded = true;
			error = '';
		} catch (e) {
			error = e.message;
		}
	}

	$effect(() => {
		space.id;
		days = [];
		memories = [];
		memory = null;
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

	// Élément de rang i, ou undefined tant que son mois n'est pas chargé.
	function at(i) {
		const s = sections.findLast((s) => s.first <= i);
		if (!s) return;
		loadMonth(s.month);
		return itemAt(s, i - s.first);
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

	const moveMemory = (d) => (memory = { ...memory, index: Math.max(0, Math.min(memory.photos.length - 1, memory.index + d)) });

	async function removeMemory(item) {
		await remove(item);
		memory = null;
		memories = await api('GET', `/spaces/${space.id}/memories?date=${todayKey}`);
	}

	async function changedMemory() {
		memory = null;
		await changed();
		memories = await api('GET', `/spaces/${space.id}/memories?date=${todayKey}`);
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
		if (!confirm(t('photos.confirm_trash', { count: selected.size }))) return;
		forSelected(async (ids) => {
			const all = Object.values(items).flat();
			for (const id of ids) {
				const item = all.find((i) => i.id === id);
				if (item) await api('DELETE', `/spaces/${space.id}/files?path=${encodeURIComponent(item.path)}`);
			}
		});
	}

	const removeFromAlbum = () => forSelected((ids) => api('DELETE', `/albums/${album.id}/items`, { media: ids }));

	// Ctrl+A sélectionne toutes les photos affichées (celles de l'album, le cas échéant), Suppr les met à la corbeille.
	function keydown(event) {
		if (busy(event) || open !== null || memory) return;
		if (primary(event) && event.key.toLowerCase() === 'a') {
			event.preventDefault();
			selecting = true;
			selectRange(0, total - 1);
		} else if (!event.ctrlKey && !event.metaKey && !event.altKey && selecting) {
			if (event.key === 'Escape') stopSelecting();
			else if (event.key === 'Delete' && selected.size && canWrite) (event.preventDefault(), trashSelected());
		}
	}

	function clicked(event, item, index) {
		const range = event.shiftKey && anchor !== null;
		const tick = !!event.target.closest('.pick'); // le rond de la photo
		if (!selecting && !tick && !event.shiftKey && !event.ctrlKey && !event.metaKey) return (open = index);
		if (!item) return;
		selecting = true;
		if (range) return selectRange(Math.min(anchor, index), Math.max(anchor, index));
		if (!selected.delete(item.id)) selected.add(item.id);
		anchor = index;
	}

	// Une plage peut couvrir des jours pas encore chargés.
	async function selectRange(from, to) {
		for (const s of sections.filter((s) => s.first <= to && s.first + s.count > from)) {
			await loadMonth(s.month);
			for (const item of dayItems(s).slice(Math.max(0, from - s.first), to - s.first + 1)) selected.add(item.id);
		}
	}

	const allSelected = (list) => !!list.length && list.every((i) => selected.has(i.id));

	// Coche ou décoche une journée ou un mois entier.
	async function toggleGroup(month, list) {
		selecting = true;
		await loadMonth(month);
		const chosen = list();
		const all = allSelected(chosen);
		for (const item of chosen) {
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

<svelte:window onkeydown={keydown} />

<div class={{ photos: true, selecting }}>
	<header>
		<h2>{album ? album.name : spaceName(space.name)}</h2>
		<button onclick={() => (selecting ? stopSelecting() : (selecting = true))}>{#if selecting}<X size={17} />{t('common.cancel')}{:else}<CheckSquare size={17} />{t('files.select')}{/if}</button>
		{#if canWrite && !album}
			<label class="button primary"><ImagePlus size={18} />{t('photos.add')}<input type="file" multiple hidden accept="image/*,video/*,.heic,.heif" onchange={picked} /></label>
		{/if}
	</header>
	{#if selecting}
		<div class="selection">
			<strong>{t('selection.count', { count: selected.size })}</strong>
			<span class="muted hint">{t('photos.shift_hint')}</span>
			{#if selected.size}
				{#if canWrite}<button onclick={() => (actions = 'album')}>{t('photos.add_to_album')}</button>{/if}
				<button onclick={() => (actions = 'transfer')}>{t('photos.copy_or_move')}</button>
				{#if canWrite && album}<button onclick={removeFromAlbum}>{t('photos.remove_from_album')}</button>{/if}
				{#if canWrite}<button class="danger" onclick={trashSelected}>{t('common.trash')}</button>{/if}
			{/if}
		</div>
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if loaded && !total}<p class="muted">{t('photos.none')}</p>{/if}

	<div class="timeline">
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
				{#if memories.length}
					<div class="frames" style:height="{memoryHeight}px">
						<Memories items={memories} {today} onopen={(photos) => (memory = { photos, index: 0 })} />
					</div>
				{/if}
				{#each visibleMonths as m (m.month)}
					{const on = $derived(allSelected(items[m.month] ?? []))}
					<h3 style:top="{m.top}px">
						<button class={{ group: true, on }} aria-pressed={on} title={t('photos.select_month')} onclick={() => toggleGroup(m.month, () => items[m.month] ?? [])}>
							<span class="tick"><Check size={13} /></span>{monthName(m.month)}
						</button>
					</h3>
				{/each}
				{#each visible as s (s.day)}
					{const on = $derived(allSelected(dayItems(s)))}
					<h4 style:top="{s.top}px" style:left="{s.col * (cell + GAP)}px" style:max-width="{Math.min(s.count, cols) * (cell + GAP)}px">
						<button class={{ group: true, on }} aria-pressed={on} title={t('photos.select_day')} onclick={() => toggleGroup(s.month, () => dayItems(s))}>
							<span class="tick"><Check size={11} /></span><span class="text">{dayName(s.day)}</span>
						</button>
					</h4>
					{#each s.cells as i (i)}
						{const item = $derived(itemAt(s, i))}
						<button
							class="cell"
							style:top="{s.top + HEADER + Math.floor(i / cols) * (cell + GAP)}px"
							style:left="{(s.col + (i % cols)) * (cell + GAP)}px"
							style:width="{cell}px"
							style:height="{cell}px"
							aria-label={item?.path ?? t('common.loading_short')}
							aria-pressed={selecting ? selected.has(item?.id) : undefined}
							onclick={(e) => clicked(e, item, s.first + i)}
						>
							{#if item}<span class="tick pick" aria-hidden="true"><Check size={13} /></span>{/if}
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
		<!-- Toujours en place : la grille est mesurée d'emblée à sa bonne largeur. -->
		<Scrubber {marks} full={fullHeight} view={height} position={scrollTop} onjump={(top) => (scroller.scrollTop = top)} />
	</div>
</div>

{#if open !== null}
	<Viewer item={at(open)} {space} {spaces} onchange={changed} hasPrevious={open > 0} hasNext={open < total - 1} onmove={(d) => (open = Math.min(total - 1, Math.max(0, open + d)))} onclose={() => (open = null)} onremove={remove} />
{/if}

{#if memory}
	<Viewer item={memory.photos[memory.index]} {space} {spaces} onchange={changedMemory} hasPrevious={memory.index > 0} hasNext={memory.index < memory.photos.length - 1} onmove={moveMemory} onclose={() => (memory = null)} onremove={removeMemory} />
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
	.timeline {
		display: flex;
		gap: 0.3rem;
		flex: 1;
		min-height: 12rem;
	}
	.scroller {
		flex: 1;
		min-width: 0;
		overflow: hidden scroll;
		scrollbar-width: none; /* la frise la remplace */
	}
	.frames {
		position: absolute;
		inset: 0 0 auto;
	}
	.canvas {
		position: relative;
	}
	h3,
	h4 {
		position: absolute;
		margin: 0;
		white-space: nowrap;
	}
	h3 {
		line-height: 46px;
		font-size: 1.15rem;
	}
	h4 {
		line-height: 34px;
		font-size: 0.85rem;
		font-weight: 500;
		overflow: hidden;
		padding-right: 0.6rem;
	}
	.text {
		overflow: hidden;
		text-overflow: ellipsis;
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
	.group {
		max-width: 100%;
		min-height: 0;
		color: inherit;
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
		flex: none;
		width: 1.15rem;
		height: 1.15rem;
		border: 1.5px solid var(--muted);
		border-radius: 999px;
		color: transparent;
	}
	.group.on .tick {
		background: var(--accent);
		border-color: var(--accent);
		color: var(--on-accent);
	}
	@media (hover: none) {
		.hint {
			display: none;
		}
	}
	/* Les ronds n'apparaissent qu'au survol, ou pendant une sélection. */
	.tick {
		opacity: 0;
	}
	.group:hover .tick,
	.group:focus-visible .tick,
	.group.on .tick,
	.cell:hover .pick,
	.selecting .tick {
		opacity: 1;
	}
	.pick {
		position: absolute;
		top: 6px;
		left: 6px;
		z-index: 1;
		border-color: white;
		background: rgb(0 0 0 / 0.35);
		box-shadow: 0 1px 4px rgb(0 0 0 / 0.4);
	}
	.pick:hover {
		color: white;
	}
	.cell[aria-pressed='true'] .pick {
		background: var(--accent);
		border-color: var(--accent);
		color: var(--on-accent);
	}
	/* Sans souris, pas de survol : les titres gardent leur rond. */
	@media (hover: none) {
		.group .tick {
			opacity: 1;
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
