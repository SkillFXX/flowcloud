<script>
	import { t, spaceName } from './i18n.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import { SlidersHorizontal, Sparkles } from '@lucide/svelte';
	import { api, features, openFile } from './api.js';
	let { q, navigate, scope = null } = $props();
	let results = $state(null);
	let status = $state({ pending: 0, failed: 0 });
	let error = $state('');
	// Filtres : champs interrogés, type de fichier, dates de modification.
	let showFilters = $state(false);
	let filters = $state({ name: true, folder: true, content: true, type: '', after: '', before: '' });
	let meaning = $state(false); // chercher par le sens plutôt que par les mots
	const fieldsOf = () => ['name', 'folder', 'content'].filter((f) => filters[f]);
	const active = $derived((!meaning && !(filters.name && filters.folder && filters.content)) || filters.type || filters.after || filters.before);
	const types = {
		document: t('search.type_document'),
		sheet: t('search.type_sheet'),
		slides: t('search.type_slides'),
		image: t('search.type_image'),
		video: t('search.type_video'),
		audio: t('search.type_audio'),
		archive: t('search.type_archive'),
		folder: t('search.type_folder')
	};

	async function load() {
		const asked = q;
		const params = new URLSearchParams({ q: asked });
		if (scope) {
			params.set('in', scope.space);
			params.set('inpath', scope.path);
		}
		if (meaning) params.set('mode', 'meaning');
		else if (fieldsOf().length && fieldsOf().length < 3) params.set('fields', fieldsOf().join(','));
		for (const k of ['type', 'after', 'before']) if (filters[k]) params.set(k, filters[k]);
		try {
			const [found, st] = await Promise.all([api('GET', `/search?${params}`), api('GET', '/search/status')]);
			if (asked !== q || params.has('mode') !== meaning) return;
			results = found;
			status = st;
			error = '';
		} catch (e) {
			if (asked !== q || params.has('mode') !== meaning) return;
			error = e.message;
		}
	}
	$effect(() => {
		q;
		meaning;
		scope?.space;
		scope?.path;
		fieldsOf();
		filters.type;
		filters.after;
		filters.before;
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

	const parent = (p) => p.split('/').slice(0, -1).join('/');
	const goTo = (r, path) => navigate({ view: r.space.startsWith('p') ? 'shared' : 'files', space: r.space, path });

	function open(r) {
		if (r.dir) goTo(r, r.path);
		else openFile(r.space, r.path, r.name, !meaning && r.snippet && q, r.page);
	}

</script>

<h2>{scope ? (scope.path ? t('search.results_in', { q, name: scope.path.split('/').pop() }) : t('search.results_in_here', { q })) : t('search.results', { q })}</h2>
<div class="filters">
	{#if features.meaning}
		<div class="modes">
			<button class={{ on: !meaning }} aria-pressed={!meaning} onclick={() => (meaning = false)}>{t('search.by_words')}</button>
			<button class={{ on: meaning }} aria-pressed={meaning} onclick={() => (meaning = true)}><Sparkles size={16} />{t('search.by_meaning')}</button>
		</div>
	{/if}
	<button class={{ link: true, on: active }} onclick={() => (showFilters = !showFilters)}><SlidersHorizontal size={16} />{t('search.filters')}</button>
	{#if showFilters}
		<div class="panel-filters">
			{#if !meaning}<fieldset>
				<legend>{t('search.in')}</legend>
				<label><input type="checkbox" bind:checked={filters.name} /> {t('search.in_name')}</label>
				<label><input type="checkbox" bind:checked={filters.folder} /> {t('search.in_folder')}</label>
				{#if features.content}<label><input type="checkbox" bind:checked={filters.content} /> {t('search.in_content')}</label>{/if}
			</fieldset>{/if}
			<label>{t('common.type')}
				<select bind:value={filters.type}>
					<option value="">{t('search.type_any')}</option>
					{#each Object.entries(types) as [k, label]}<option value={k}>{label}</option>{/each}
				</select>
			</label>
			<label>{t('search.after')}<input type="date" bind:value={filters.after} /></label>
			<label>{t('search.before')}<input type="date" bind:value={filters.before} /></label>
		</div>
	{/if}
</div>
{#if !features.content}
	<p class="muted">{t('search.names_only')}</p>
{:else if status.down}
	<p class="muted">{t('search.down')}</p>
{:else if status.pending}
	<p class="muted">{t('search.pending', { count: status.pending })} <button class="link" onclick={load}>{t('common.refresh')}</button></p>
{/if}
{#if status.failed}<p class="muted">{t('search.failed', { count: status.failed })}</p>{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if results?.length}
	<ul class="results">
		{#each results as r (r.space + '/' + r.path)}
			<li>
				<button class="link name" onclick={() => open(r)}><FileIcon name={r.name} dir={r.dir} />{r.name}</button>
				<div class="muted small">
					{spaceName(r.where)}{parent(r.path) ? ' / ' + parent(r.path) : ''}
					<!-- Un fichier partagé seul n'a pas de dossier à ouvrir. -->
					{#if r.path}· <button class="link" onclick={() => goTo(r, parent(r.path))}>{t('search.open_folder')}</button>{/if}
				</div>
				{#if r.snippet}
					<p class="small">{#each parts(r.snippet) as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}</p>
				{/if}
			</li>
		{/each}
	</ul>
{:else if results}
	<p class="muted">{t('search.none')}</p>
{/if}

<style>
	.modes {
		display: flex;
		gap: 0.4rem;
		margin-bottom: 0.4rem;
	}
	.modes .on {
		border-color: var(--accent);
	}
	.filters {
		margin-bottom: 0.6rem;
	}
	.filters .on {
		color: var(--accent);
	}
	.panel-filters {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: 0.9rem;
		margin-top: 0.5rem;
	}
	.panel-filters label,
	.panel-filters fieldset {
		display: flex;
		flex-direction: column;
		gap: 0.25rem;
		font-size: 0.9rem;
	}
	.panel-filters fieldset {
		flex-direction: row;
		align-items: center;
		gap: 0.7rem;
		border: 0;
		padding: 0;
		margin: 0;
	}
	.panel-filters fieldset label {
		flex-direction: row;
		align-items: center;
	}
	.results {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		padding: 0.6rem 0.2rem;
		border-bottom: 1px solid var(--line);
		overflow-wrap: anywhere;
	}
	li:last-child {
		border-bottom: 0;
	}
	.name {
		font-weight: 500;
		text-align: left;
	}
	.small {
		font-size: 0.85rem;
	}
	p.small {
		margin: 0.3rem 0 0;
	}
</style>
