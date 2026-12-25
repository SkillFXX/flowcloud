<script>
	import { t, spaceName } from './i18n.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import { Sparkles } from '@lucide/svelte';
	import { api, features, formatDate, formatSize, openFile, thumbUrl } from './api.js';
	let { q, navigate, scope = null } = $props();
	let results = $state(null);
	let status = $state({ pending: 0, failed: 0 });
	let error = $state('');
	let filters = $state({ fields: '', type: '', period: '', after: '', before: '' });
	let meaning = $state(false); // chercher par le sens plutôt que par les mots
	const types = [
		['', t('search.type_any')],
		['folder', t('search.type_folder')],
		['document', t('search.type_document')],
		['sheet', t('search.type_sheet')],
		['slides', t('search.type_slides')],
		['image', t('search.type_image')],
		['video', t('search.type_video')],
		['audio', t('search.type_audio')],
		['archive', t('search.type_archive')]
	];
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

<h2>{scope ? (scope.path ? t('search.results_in', { q, name: scope.path.split('/').pop() }) : t('search.results_in_here', { q })) : t('search.results', { q })}</h2>

<div class="chips" role="group" aria-label={t('common.type')}>
	{#each types as [value, label] (value)}
		<button class={{ on: filters.type === value }} aria-pressed={filters.type === value} onclick={() => (filters.type = value)}>{label}</button>
	{/each}
</div>
<div class="bar">
	<span class="muted" role="status">{results && !near ? t('search.count', { count: results.length }) : ''}</span>
	{#if features.meaning}
		<button class={{ on: meaning }} aria-pressed={meaning} onclick={() => (meaning = !meaning)}><Sparkles size={16} />{t('search.by_meaning')}</button>
	{/if}
	{#if !meaning}
		<select aria-label={t('search.in')} bind:value={filters.fields}>
			<option value="">{t(features.content ? 'search.in_all' : 'search.in_name')}</option>
			{#if features.content}
				<option value="name">{t('search.in_name')}</option>
				<option value="content">{t('search.in_content')}</option>
			{/if}
			<option value="folder">{t('search.in_folder')}</option>
		</select>
	{/if}
	<select aria-label={t('search.date')} bind:value={filters.period}>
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
</div>

{#if features.content && status.down}
	<p class="muted">{t('search.down')}</p>
{:else if features.content && status.pending}
	<p class="muted">{t('search.pending', { count: status.pending })} <button class="link" onclick={load}>{t('common.refresh')}</button></p>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if results?.length}
	{#if near}<p>{t('search.near')}</p>{/if}
	<ul class="results">
		{#each results as r (r.space + '/' + r.path)}
			<li>
				<button class="hit" onclick={() => open(r)}>
					<span class="preview">
						<FileIcon name={r.name} dir={r.dir} size={24} />
						{#if !r.dir}<img src={thumbUrl(r.space, r.path, r.modified)} alt="" loading="lazy" onerror={(e) => e.currentTarget.remove()} />{/if}
					</span>
					<span class="what">
						<strong>{@render text(marked(r.name))}</strong>
						{#if r.snippet}<span class="snippet">{@render text(parts(r.snippet))}</span>{/if}
					</span>
				</button>
				<div class="muted meta">
					<!-- Un fichier partagé seul n'a pas de dossier à ouvrir. -->
					{#if r.path}<button class="link" title={t('search.open_folder')} onclick={() => goTo(r, parent(r.path))}>{place(r)}</button>{:else}<span>{place(r)}</span>{/if}
					<span class="facts">{r.dir ? '' : formatSize(r.size) + ' · '}{formatDate(r.modified)}</span>
				</div>
			</li>
		{/each}
	</ul>
{:else if results}
	<p class="muted">{t('search.none')}</p>
	{#if status.failed}<p class="muted">{t('search.failed', { count: status.failed })}</p>{/if}
{/if}

<style>
	h2 {
		overflow-wrap: anywhere;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
	}
	@media (max-width: 40rem) {
		.chips {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: none;
		}
	}
	.chips button {
		flex: none;
		min-height: 2rem;
		border-radius: 999px;
		font-weight: 400;
	}
	button.on {
		background: var(--accent-soft);
		border-color: var(--accent);
		color: var(--accent);
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin: 0.7rem 0 0.4rem;
		font-size: 0.9rem;
	}
	.bar > .muted {
		margin-right: auto;
	}
	.bar select,
	.bar input,
	.bar button {
		min-height: 2.2rem;
	}
	.results {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		padding: 0.35rem 0;
		border-bottom: 1px solid var(--line);
		overflow-wrap: anywhere;
	}
	li:last-child {
		border-bottom: 0;
	}
	.hit {
		width: 100%;
		justify-content: flex-start;
		align-items: flex-start;
		gap: 0.9rem;
		border: 0;
		padding: 0.4rem;
		text-align: left;
		font-weight: 400;
	}
	.preview {
		position: relative;
		flex: none;
		display: grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 8px;
		background: var(--card);
		overflow: hidden;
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
		align-self: center;
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
	}
	strong {
		font-weight: 500;
	}
	.snippet {
		font-size: 0.87rem;
		line-height: 1.45;
		color: var(--muted);
	}
	mark {
		background: var(--accent-soft);
		color: var(--accent);
		border-radius: 3px;
	}
	.meta {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		gap: 0 1rem;
		padding: 0 0.4rem 0.3rem 4.3rem;
		font-size: 0.85rem;
	}
	.meta .link {
		padding: 0;
		font-weight: 400;
		text-align: left;
		color: inherit;
	}
	.meta .link:hover {
		background: none;
		text-decoration: underline;
	}
</style>
