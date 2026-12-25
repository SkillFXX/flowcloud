<script>
	import { t } from './i18n.svelte.js';
	import { SearchX, SlidersHorizontal, X } from '@lucide/svelte';
	import { api, features, formatDate, openFile } from './api.js';
	import { itemActions, openItem, toItem } from './items.js';
	import FileList from './FileList.svelte';
	import Modal from './Modal.svelte';
	import PageHead from './PageHead.svelte';

	let { q, navigate, scope = null } = $props();
	let results = $state(null);
	let status = $state({ pending: 0, failed: 0 });
	let error = $state('');
	// Les filtres se choisissent dans une fenêtre (draft) et ne s'appliquent qu'à la validation.
	const none = { type: '', fields: '', period: '', after: '', before: '', meaning: false };
	let filters = $state({ ...none });
	let draft = $state(null);
	const meaning = $derived(filters.meaning); // chercher par le sens plutôt que par les mots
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
	const fields = $derived([
		['', t(features.content ? 'search.in_all' : 'search.in_name')],
		...(features.content ? [['name', t('search.in_name')], ['content', t('search.in_content')]] : []),
		['folder', t('search.in_folder')]
	]);
	const periods = [['', t('search.any_date')], ...[7, 30, 365].map((n) => [String(n), t('search.last_days', { count: n })]), ['custom', t('search.custom_dates')]];
	const label = (list, value) => list.find(([v]) => v === value)[1];
	// Les filtres en cours, chacun avec de quoi le retirer.
	const active = $derived(
		[
			filters.meaning && [t('search.by_meaning'), { meaning: false }],
			filters.type && [label(types, filters.type), { type: '' }],
			filters.fields && !filters.meaning && [`${t('search.in')} : ${label(fields, filters.fields)}`, { fields: '' }],
			filters.period && filters.period !== 'custom' && [label(periods, filters.period), { period: '' }],
			filters.period === 'custom' && filters.after && [`${t('search.after')} ${day(filters.after)}`, { after: '' }],
			filters.period === 'custom' && filters.before && [`${t('search.before')} ${day(filters.before)}`, { before: '' }]
		].filter(Boolean)
	);
	const day = (value) => formatDate(`${value}T00:00`);
	function apply(event) {
		event.preventDefault();
		filters = draft;
		draft = null;
	}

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

	const items = $derived(
		(results ?? []).map((r) => ({ ...toItem(r), title: marked(r.name), snippet: r.snippet ? parts(r.snippet) : null }))
	);
	const open = (it) => (it.dir ? openItem(it, navigate) : openFile(it.space, it.path, it.name, !meaning && it.snippet && q, it.page));
	async function run(action) {
		try {
			await action();
			await load();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<PageHead
	title={scope ? (scope.path ? t('search.results_folder', { name: scope.path.split('/').pop() }) : t('search.results_here')) : t('search.results_all')}
	note={results?.length && !near ? String(results.length) : ''}
>
	<button onclick={() => (draft = { ...filters })}><SlidersHorizontal size={17} />{t('search.filters')}</button>
</PageHead>
{#if active.length}
	<div class="active">
		{#each active as [text, off] (text)}
			<button title={t('search.remove_filter')} onclick={() => Object.assign(filters, off)}>{text}<X size={15} /></button>
		{/each}
	</div>
{/if}

{#if features.content && status.down}
	<p class="muted">{t('search.down')}</p>
{:else if features.content && status.pending}
	<p class="muted">{t('search.pending', { count: status.pending })}</p>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if items.length}
	{#if near}<p class="muted">{t('search.near')}</p>{/if}
	<FileList {items} onopen={open} actions={(it) => itemActions(it, { navigate, run, open: () => open(it) })} />
{:else if results}
	<div class="empty muted">
		<SearchX size={44} />
		<p>{t('search.none')}</p>
		{#if status.failed}<p>{t('search.failed', { count: status.failed })}</p>{/if}
	</div>
{/if}

{#if draft}
	<Modal title={t('search.filters')} onclose={() => (draft = null)}>
		<form onsubmit={apply}>
			{#if features.meaning}
				<label class="line">{t('search.by_meaning')}<input type="checkbox" role="switch" bind:checked={draft.meaning} /></label>
			{/if}
			<label>{t('common.type')}
				<select bind:value={draft.type}>{#each types as [value, text] (value)}<option {value}>{text}</option>{/each}</select>
			</label>
			{#if !draft.meaning}
				<label>{t('search.in')}
					<select bind:value={draft.fields}>{#each fields as [value, text] (value)}<option {value}>{text}</option>{/each}</select>
				</label>
			{/if}
			<label>{t('search.date')}
				<select bind:value={draft.period}>{#each periods as [value, text] (value)}<option {value}>{text}</option>{/each}</select>
			</label>
			{#if draft.period === 'custom'}
				<div class="dates">
					<label>{t('search.after')}<input type="date" bind:value={draft.after} /></label>
					<label>{t('search.before')}<input type="date" bind:value={draft.before} /></label>
				</div>
			{/if}
			<footer>
				<button type="button" onclick={() => (draft = { ...none })}>{t('search.clear')}</button>
				<button class="primary">{t('search.apply')}</button>
			</footer>
		</form>
	</Modal>
{/if}

<style>
	.active {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		margin-bottom: 0.8rem;
	}
	.active button {
		min-height: 1.9rem;
		padding: 0.1rem 0.6rem 0.1rem 0.8rem;
		border-color: var(--accent);
		border-radius: 999px;
		background: var(--accent-soft);
		color: var(--accent);
		font-size: 0.87rem;
		font-weight: 400;
	}
	form,
	label {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
	}
	form {
		gap: 1rem;
	}
	.line {
		flex-direction: row;
		align-items: center;
		justify-content: space-between;
	}
	.dates {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 0.8rem;
	}
	.dates input {
		width: 100%;
	}
	footer {
		display: flex;
		justify-content: flex-end;
		gap: 0.6rem;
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
</style>
