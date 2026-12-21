<script>
	import { t, spaceName } from './i18n.svelte.js';
	import FileIcon from './FileIcon.svelte';
	import { api, features, openFile } from './api.js';
	let { q, navigate, scope = null } = $props();
	let results = $state(null);
	let status = $state({ pending: 0, failed: 0 });
	let error = $state('');

	async function load() {
		const asked = q;
		try {
			const [found, st] = await Promise.all([api('GET', `/search?q=${encodeURIComponent(asked)}${scope ? `&in=${encodeURIComponent(scope.space)}&inpath=${encodeURIComponent(scope.path)}` : ''}`), api('GET', '/search/status')]);
			if (asked !== q) return;
			results = found;
			status = st;
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		q;
		scope?.space;
		scope?.path;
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
		else openFile(r.space, r.path, r.name);
	}

</script>

<h2>{scope ? (scope.path ? t('search.results_in', { q, name: scope.path.split('/').pop() }) : t('search.results_in_here', { q })) : t('search.results', { q })}</h2>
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
