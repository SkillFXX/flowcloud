<script>
	import { t, spaceName } from './i18n.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import { FolderOpen, LayoutGrid, List, SearchX, Sparkles, X } from '@lucide/svelte';
	import { api, features, formatDate, formatSize, openFile, thumbUrl } from './api.js';
	let { q, navigate, scope = null } = $props();
	let results = $state(null);
	let status = $state({ pending: 0, failed: 0 });
	let error = $state('');
	let filters = $state({ fields: '', type: '', period: '', after: '', before: '' });
	let meaning = $state(false); // chercher par le sens plutôt que par les mots
	const types = [
		['', t('search.all_types')],
		['folder', t('search.type_folder')],
		['document', t('search.type_document')],
		['sheet', t('search.type_sheet')],
		['slides', t('search.type_slides')],
		['image', t('search.type_image')],
		['video', t('search.type_video')],
		['audio', t('search.type_audio')],
		['archive', t('search.type_archive')]
	];
	const filtered = $derived(!!(filters.type || filters.fields || filters.period));
	const clear = () => (filters = { fields: '', type: '', period: '', after: '', before: '' });
	// Dossiers puis fichiers, comme dans l'explorateur ; chaque groupe garde l'ordre de pertinence.
	const groups = $derived([
		[t('files.folders'), (results ?? []).filter((r) => r.dir)],
		[t('files.files'), (results ?? []).filter((r) => !r.dir)]
	]);
	let view = $state(localStorage.getItem('searchView') === 'grid' ? 'grid' : 'list');
	const near = $derived(!!results?.[0]?.near);

	// Une période est un nombre de jours, ou « custom » pour choisir les dates.
	function dates() {
		if (filters.period === 'custom') return { after: filters.after, before: filters.before };
		if (!filters.period) return {};
		const d = new Date();
		d.setDate(d.getDate() - Number(filters.period));
		return { after: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}` };
	}
	const query = $derived.by(() => {
		const params = new URLSearchParams({ q });
		if (scope) {
			params.set('in', scope.space);
			params.set('inpath', scope.path);
		}
		if (meaning) params.set('mode', 'meaning');
		else if (filters.fields) params.set('fields', filters.fields);
		for (const [k, v] of Object.entries({ type: filters.type, ...dates() })) if (v) params.set(k, v);
		return params.toString();
	});

	async function load() {
		const asked = query;
		try {
			const [found, st] = await Promise.all([api('GET', `/search?${asked}`), api('GET', '/search/status')]);
			if (asked !== query) return;
			results = found;
			status = st;
			error = '';
		} catch (e) {
			if (asked === query) error = e.message;
		}
	}
	$effect(() => {
		query;
		results = null;
		load();
	});

	// Tant que des documents sont en cours d'analyse, les résultats se complètent tout seuls.
	$effect(() => {
		if (!features.content || status.down || !status.pending) return;
		const timer = setInterval(load, 5000);
		return () => clearInterval(timer);
	});

	// Découpe l'extrait sans jamais l'interpréter comme du HTML.
	const parts = (snippet) =>
		snippet.split('\u0001').flatMap((chunk, i) => {
			if (!i) return [{ text: chunk }];
			const [hit, rest = ''] = chunk.split('\u0002');
			return [{ text: hit, hit: true }, { text: rest }];
		});

	// Surligne les mots cherchés dans le nom, sans tenir compte des accents ni des majuscules.
	const plain = (c) => c.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
	const words = $derived(q.replaceAll('"', ' ').split(/\s+/).filter(Boolean).map(plain));
	function marked(name) {
		if (meaning || near) return [{ text: name }];
		const chars = [...name.normalize('NFC')];
		let folded = '';
		const at = []; // position dans le nom de chaque caractère simplifié
		chars.forEach((c, i) => {
			for (const x of plain(c)) {
				folded += x;
				for (let k = 0; k < x.length; k++) at.push(i);
			}
		});
		const hits = new Set();
		for (const word of words) {
			for (let i = word ? folded.indexOf(word) : -1; i >= 0; i = folded.indexOf(word, i + 1)) {
				for (let k = i; k < i + word.length; k++) hits.add(at[k]);
			}
		}
		const out = [];
		chars.forEach((c, i) => {
			const hit = hits.has(i);
			if (out.length && out.at(-1).hit === hit) out.at(-1).text += c;
			else out.push({ text: c, hit });
		});
		return out;
	}

	const parent = (p) => p.split('/').slice(0, -1).join('/');
	const goTo = (r, path) => navigate({ view: r.space.startsWith('p') ? 'shared' : 'files', space: r.space, path });
	const place = (r) => [spaceName(r.where), ...parent(r.path).split('/').filter(Boolean)].join(' / ');

	function open(r) {
		if (r.dir) goTo(r, r.path);
		else openFile(r.space, r.path, r.name, !meaning && r.snippet && q, r.page);
	}
</script>

{#snippet text(list)}{#each list as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}{/snippet}

<header>
	<h2>{scope ? (scope.path ? t('search.results_in', { q, name: scope.path.split('/').pop() }) : t('search.results_in_here', { q })) : t('search.results', { q })}</h2>
	<span class="muted" role="status">{results?.length && !near ? t('search.count', { count: results.length }) : ''}</span>
	<button class="icon" title={view === 'grid' ? t('files.view_list') : t('files.view_grid')} aria-label={view === 'grid' ? t('files.view_list') : t('files.view_grid')} onclick={() => localStorage.setItem('searchView', (view = view === 'grid' ? 'list' : 'grid'))}>
		{#if view === 'grid'}<List size={19} />{:else}<LayoutGrid size={19} />{/if}
	</button>
</header>
<div class="bar">
	<select class={{ on: filters.type }} aria-label={t('common.type')} bind:value={filters.type}>
		{#each types as [value, label] (value)}<option {value}>{label}</option>{/each}
	</select>
	{#if !meaning}
		<select class={{ on: filters.fields }} aria-label={t('search.in')} bind:value={filters.fields}>
			<option value="">{t(features.content ? 'search.in_all' : 'search.in_name')}</option>
			{#if features.content}
				<option value="name">{t('search.in_name')}</option>
				<option value="content">{t('search.in_content')}</option>
			{/if}
			<option value="folder">{t('search.in_folder')}</option>
		</select>
	{/if}
	<select class={{ on: filters.period }} aria-label={t('search.date')} bind:value={filters.period}>
		<option value="">{t('search.any_date')}</option>
		<option value="7">{t('search.last_days', { count: 7 })}</option>
		<option value="30">{t('search.last_days', { count: 30 })}</option>
		<option value="365">{t('search.last_days', { count: 365 })}</option>
		<option value="custom">{t('search.custom_dates')}</option>
	</select>
	{#if filters.period === 'custom'}
		<label>{t('search.after')} <input type="date" bind:value={filters.after} /></label>
		<label>{t('search.before')} <input type="date" bind:value={filters.before} /></label>
	{/if}
	{#if features.meaning}
		<button class={{ on: meaning }} aria-pressed={meaning} onclick={() => (meaning = !meaning)}><Sparkles size={16} />{t('search.by_meaning')}</button>
	{/if}
	{#if filtered}<button class="link" onclick={clear}><X size={16} />{t('search.clear')}</button>{/if}
</div>

{#if features.content && status.down}
	<p class="muted">{t('search.down')}</p>
{:else if features.content && status.pending}
	<p class="muted">{t('search.pending', { count: status.pending })}</p>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if results?.length}
	{#if near}<p class="muted">{t('search.near')}</p>{/if}
	{#each groups as [title, list] (title)}
		{#if list.length}
			<h3>{title}</h3>
			<ul class={view}>
				{#each list as r (r.space + '/' + r.path)}
					<li>
						<span class="preview">
							<FileIcon name={r.name} dir={r.dir} size={view === 'grid' && !r.dir ? 52 : 22} />
							{#if !r.dir}<img src={thumbUrl(r.space, r.path, r.modified)} alt="" loading="lazy" onload={(e) => e.currentTarget.parentElement.classList.add('ready')} onerror={(e) => e.currentTarget.remove()} />{/if}
						</span>
						<div class="what">
							<button class="name" title={r.name} onclick={() => open(r)}>{@render text(marked(r.name))}</button>
							<span class="place" title={place(r)}>{place(r)}</span>
							{#if r.snippet && view === 'list'}<span class="snippet">{@render text(parts(r.snippet))}</span>{/if}
						</div>
						<span class="fact size">{r.dir ? '' : formatSize(r.size)}</span>
						<span class="fact date">{formatDate(r.modified)}</span>
						<!-- Un fichier partagé seul n'a pas de dossier à ouvrir. -->
						{#if r.path}<button class="icon folder" title={t('search.open_folder')} aria-label={t('search.open_folder')} onclick={() => goTo(r, parent(r.path))}><FolderOpen size={18} /></button>{/if}
					</li>
				{/each}
			</ul>
		{/if}
	{/each}
{:else if results}
	<div class="empty muted">
		<SearchX size={44} />
		<p>{t('search.none')}</p>
		{#if status.failed}<p>{t('search.failed', { count: status.failed })}</p>{/if}
	</div>
{/if}

<style>
	header {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding-top: 0.5rem;
	}
	h2 {
		margin: 0;
		font-size: 1.15rem;
		min-width: 0;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	header .muted {
		flex: none;
		font-size: 0.87rem;
	}
	header button {
		margin-left: auto;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin: 0.4rem 0 0.8rem;
		font-size: 0.9rem;
	}
	.bar select,
	.bar input,
	.bar button {
		min-height: 2.1rem;
		padding-block: 0.2rem;
	}
	.bar .on {
		background: var(--accent-soft);
		border-color: var(--accent);
		color: var(--accent);
	}
	.bar option {
		background: var(--card);
		color: var(--text);
	}
	h3 {
		font-size: 0.95rem;
		margin: 0.9rem 0 0.4rem;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		position: relative;
		min-width: 0;
		border-radius: 8px;
	}
	li:hover {
		background: var(--hover);
	}
	.name {
		display: block;
		max-width: 100%;
		min-height: 0;
		padding: 0;
		border: 0;
		background: none;
		text-align: left;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	/* Toute la ligne ouvre l'élément, sauf le bouton du dossier, placé au-dessus. */
	.name::after {
		content: '';
		position: absolute;
		inset: 0;
		border-radius: inherit;
	}
	.name:focus-visible {
		outline: 0;
	}
	.name:focus-visible::after {
		outline: 2px solid var(--accent);
		border-radius: 8px;
	}
	.preview {
		position: relative;
		flex: none;
		display: grid;
		place-items: center;
		overflow: hidden;
		border-radius: 7px;
	}
	/* L'icône ne sert que tant que l'aperçu manque. */
	.preview:global(.ready) :global(svg) {
		display: none;
	}
	.preview img {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.what {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.1rem;
	}
	.place,
	.fact {
		max-width: 100%;
		font-size: 0.85rem;
		color: var(--muted);
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	.snippet {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		overflow-wrap: anywhere;
		margin-top: 0.15rem;
		font-size: 0.87rem;
		line-height: 1.4;
		color: var(--muted);
	}
	mark {
		background: none;
		color: var(--accent);
		font-weight: 600;
	}
	.folder {
		position: relative;
		z-index: 1;
		color: var(--muted);
	}

	.list li {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 0.35rem 0.3rem 0.35rem 0.5rem;
	}
	.list .preview {
		width: 2.5rem;
		height: 2.5rem;
	}
	.list .fact {
		flex: none;
		text-align: right;
	}
	.list .size {
		min-width: 4.5rem;
	}
	.list .date {
		width: 6.5rem;
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(13rem, 1fr));
		gap: 0.8rem;
	}
	.grid li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		padding: 0.5rem;
		background: var(--card);
		border-radius: var(--radius);
	}
	.grid li:hover {
		background: var(--hover);
	}
	.grid .preview {
		width: 2rem;
		height: 2rem;
	}
	.grid li:has(.size:not(:empty)) .preview {
		width: 100%;
		height: auto;
		aspect-ratio: 4 / 3;
		background: var(--panel);
	}
	.grid .fact {
		display: none;
	}

	p.muted {
		font-size: 0.9rem;
	}
	.empty {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 0.6rem;
		padding: 4rem 1rem;
		text-align: center;
	}
	.empty p {
		margin: 0;
	}
	@media (max-width: 40rem) {
		.list .size,
		.list .date {
			display: none;
		}
		.bar {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: none;
		}
		.bar > :global(*) {
			flex: none;
		}
		.grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			gap: 0.5rem;
		}
	}
</style>
