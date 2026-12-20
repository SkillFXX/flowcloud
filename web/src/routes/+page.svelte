<script>
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, features } from '#lib/api.js';
	import Login from '#lib/Login.svelte';
	import Explorer from '#lib/Explorer.svelte';
	import Trash from '#lib/Trash.svelte';
	import Admin from '#lib/Admin.svelte';
	import MyShares from '#lib/MyShares.svelte';
	import SharedWithMe from '#lib/SharedWithMe.svelte';
	import Search from '#lib/Search.svelte';
	import PhotoLibrary from '#lib/PhotoLibrary.svelte';

	let status = $state(null);
	let spaces = $state([]);
	let received = $state(null);
	let error = $state('');

	const params = $derived(page.url.searchParams);
	const view = $derived(params.get('view') || 'files');
	const path = $derived(params.get('path') || '');
	const q = $derived(params.get('q') || '');

	function search(event) {
		event.preventDefault();
		const value = new FormData(event.currentTarget).get('q').trim();
		if (value.length >= 2) goto(`?${new URLSearchParams({ view: 'search', q: value })}`);
	}
	const space = $derived(spaces.find((s) => s.id === Number(params.get('space'))) ?? spaces.find((s) => s.kind === 'files'));

	async function load() {
		try {
			status = await api('GET', '/status');
			features.office = status.office;
			if (status.user) spaces = await api('GET', '/spaces');
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	load();

	// Recharge les éléments reçus à chaque navigation : un partage peut apparaître ou disparaître.
	$effect(() => {
		page.url.search;
		if (status?.user) api('GET', '/shared-with-me').then((list) => (received = list), (e) => (error = e.message));
	});
	const incoming = $derived(received?.find((r) => `p${r.id}` === params.get('space')));

	// L'adresse porte la navigation : le bouton « retour » du navigateur fonctionne.
	function navigate({ view = 'files', space: id = space?.id, path = '', tab, album }) {
		const q = new URLSearchParams({ view, space: String(id) });
		if (path) q.set('path', path);
		if (tab) q.set('tab', tab);
		if (album) q.set('album', String(album));
		goto(`?${q}`);
	}

	async function logout() {
		await api('POST', '/logout');
		location.href = '/';
	}
</script>

{#if error}
	<p class="error" style="padding:1rem">{error}</p>
{:else if status && !status.user}
	{#if status.configured || status.canSetup}
		<Login setup={!status.configured} ondone={load} />
	{:else}
		<p style="padding:1rem">FlowCloud n’est pas encore configuré. Créez le premier compte depuis le serveur, via http://localhost:8090.</p>
	{/if}
{:else if status && space}
	<div class="layout">
		<aside>
			<strong class="brand">FlowCloud</strong>
			<div class="group muted">Fichiers</div>
			{#each spaces.filter((s) => s.kind === 'files') as s}
				<button class={{ active: view === 'files' && space.id === s.id }} onclick={() => navigate({ space: s.id })}>{s.name}</button>
			{/each}
			<div class="group muted">Photos</div>
			{#each spaces.filter((s) => s.kind === 'photos') as s}
				<button class={{ active: view === 'files' && space.id === s.id }} onclick={() => navigate({ space: s.id })}>{s.name}</button>
			{/each}
			<div class="group muted">Partages</div>
			<button class={{ active: view === 'shared' }} onclick={() => navigate({ view: 'shared' })}>Partagés avec moi</button>
			<button class={{ active: view === 'shares' }} onclick={() => navigate({ view: 'shares' })}>Mes partages</button>
			<div class="group muted">{space.name}</div>
			{#if space.role !== 'viewer'}
				<button class={{ active: view === 'trash' }} onclick={() => navigate({ view: 'trash' })}>Corbeille</button>
			{/if}
			<div class="bottom">
				{#if status.user.admin}<button class={{ active: view === 'admin' }} onclick={() => navigate({ view: 'admin' })}>Administration</button>{/if}
				<button onclick={logout}>Déconnexion ({status.user.username})</button>
			</div>
		</aside>
		<main>
			<form class="search" role="search" onsubmit={search} hidden={view === 'files' && space.kind === 'photos'}>
				<input type="search" name="q" aria-label="Rechercher" placeholder="Rechercher dans les fichiers et leur contenu…" value={q} />
				<button>Rechercher</button>
			</form>
			{#if view === 'search' && q}
				<Search {q} admin={status.user.admin} {navigate} />
			{:else if view === 'admin' && status.user.admin}
				<Admin {spaces} onchange={load} />
			{:else if view === 'shares'}
				<MyShares />
			{:else if view === 'shared' && incoming?.dir}
				{#key incoming.id}
					<Explorer
						space={{ id: `p${incoming.id}`, name: incoming.name, role: incoming.canWrite ? 'editor' : 'viewer', shared: true }}
						{path}
						navigate={(to) => navigate({ view: 'shared', space: `p${incoming.id}`, ...to })}
					/>
				{/key}
			{:else if view === 'shared'}
				{#if received}<SharedWithMe items={received} {navigate} />{/if}
			{:else if view === 'trash' && space.role !== 'viewer'}
				<Trash {space} />
			{:else if space.kind === 'photos'}
				{#key space.id}
					<PhotoLibrary {space} {spaces} admin={status.user.admin} {navigate}
						tab={params.get('tab') || 'timeline'} albumId={Number(params.get('album')) || 0} />
				{/key}
			{:else}
				<Explorer {space} {path} {navigate} />
			{/if}
		</main>
	</div>
{/if}

<style>
	.layout {
		display: grid;
		grid-template-columns: 15rem minmax(0, 1fr);
		min-height: 100dvh;
	}
	aside {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		padding: 1rem 0.7rem;
		background: var(--panel);
		border-right: 1px solid var(--line);
	}
	aside button {
		text-align: left;
		border: 0;
		background: none;
	}
	aside button.active {
		background: var(--accent-soft);
		color: var(--accent);
	}
	.brand {
		font-size: 1.25rem;
		padding: 0 0.8rem;
	}
	.group {
		font-size: 0.75rem;
		text-transform: uppercase;
		padding: 1rem 0.8rem 0.2rem;
	}
	.bottom {
		margin-top: auto;
		display: flex;
		flex-direction: column;
	}
	main {
		padding: 1.5rem;
	}
	.search:not([hidden]) {
		display: flex;
		gap: 0.5rem;
		margin-bottom: 1.2rem;
	}
	.search input {
		flex: 1;
		min-width: 0;
	}
	@media (max-width: 45rem) {
		.layout {
			display: block;
		}
		aside {
			flex-direction: row;
			align-items: center;
			overflow-x: auto;
			white-space: nowrap;
			border-right: 0;
			border-bottom: 1px solid var(--line);
		}
		.group {
			display: none;
		}
		.bottom {
			flex-direction: row;
			margin: 0 0 0 auto;
		}
		main {
			padding: 1rem;
		}
	}
</style>
