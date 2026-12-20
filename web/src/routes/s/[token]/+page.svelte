<script>
	import { page } from '$app/state';
	import { api, join, formatSize } from '#lib/api.js';

	const base = $derived(`/public/${encodeURIComponent(page.params.token)}`);
	const path = $derived(page.url.searchParams.get('path') || '');
	let info = $state(null);
	let entries = $state([]);
	let password = $state('');
	let error = $state('');

	const content = (p, download) => `/api${base}/content?path=${encodeURIComponent(p)}${download ? '&download=1' : ''}`;

	async function load() {
		try {
			info = await api('GET', base);
			if (info.dir) entries = await api('GET', `${base}/files?path=${encodeURIComponent(path)}`);
			error = '';
		} catch (e) {
			entries = [];
			error = e.message;
		}
	}
	$effect(() => {
		base;
		path;
		load();
	});

	async function unlock(event) {
		event.preventDefault();
		try {
			await api('POST', `${base}/unlock`, { password });
			await load();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<svelte:head><meta name="robots" content="noindex" /></svelte:head>

<main>
	<h1>FlowCloud</h1>
	{#if info?.locked}
		<form onsubmit={unlock}>
			<p>Ce lien est protégé par un mot de passe.</p>
			<input type="password" aria-label="Mot de passe" required bind:value={password} />
			<button class="primary">Ouvrir</button>
		</form>
	{:else if info}
		<p class="muted">Partagé par {info.from}</p>
		<h2>{info.name}{path ? ` / ${path}` : ''}</h2>
		{#if !info.dir}
			<p><a class="button primary" href={content('', true)}>Télécharger</a> <a class="button" href={content('', false)} target="_blank">Ouvrir</a></p>
		{:else}
			{#if path}<p><a href="?path={encodeURIComponent(path.split('/').slice(0, -1).join('/'))}">↑ Dossier parent</a></p>{/if}
			{#if entries.length}<p><a class="button primary" href={content(path, true)}>Tout télécharger (ZIP)</a></p>{/if}
			<ul>
				{#each entries as entry (entry.name)}
					<li>
						{#if entry.dir}
							<a class="name" href="?path={encodeURIComponent(join(path, entry.name))}">📁 {entry.name}</a>
						{:else}
							<a class="name" href={content(join(path, entry.name), false)} target="_blank">📄 {entry.name}</a>
							<span class="muted">{formatSize(entry.size)}</span>
							<a class="button" href={content(join(path, entry.name), true)}>Télécharger</a>
						{/if}
					</li>
				{:else}
					<li class="muted">Ce dossier est vide.</li>
				{/each}
			</ul>
		{/if}
	{/if}
	{#if error}<p class="error" role="alert">{error}</p>{/if}
</main>

<style>
	main {
		max-width: 48rem;
		margin: 0 auto;
		padding: 1.5rem 1rem;
	}
	h2 {
		overflow-wrap: anywhere;
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
		max-width: 22rem;
	}
	ul {
		list-style: none;
		padding: 0;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 12px;
	}
	li {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.6rem 0.8rem;
		border-bottom: 1px solid var(--line);
	}
	li:last-child {
		border-bottom: 0;
	}
	.name {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
		color: inherit;
	}
</style>
