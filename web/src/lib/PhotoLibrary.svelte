<script>
	import { api } from './api.js';
	import Photos from './Photos.svelte';
	import PhotoMap from './PhotoMap.svelte';
	import Modal from './Modal.svelte';

	let { space, spaces, admin, tab, albumId, navigate } = $props();
	let albums = $state(null);
	let error = $state('');
	let dialog = $state(null);
	const canWrite = $derived(space.role !== 'viewer');
	const album = $derived(albums?.find((a) => a.id === albumId));

	async function loadAlbums() {
		try {
			albums = await api('GET', `/spaces/${space.id}/albums`);
		} catch (e) {
			error = e.message;
		}
	}
	$effect(() => {
		tab;
		albumId;
		loadAlbums();
	});

	const go = (to) => navigate({ space: space.id, ...to });

	async function submit(event) {
		event.preventDefault();
		try {
			if (dialog.id) await api('PUT', `/albums/${dialog.id}`, { name: dialog.name });
			else await api('POST', `/spaces/${space.id}/albums`, { name: dialog.name });
			dialog = null;
			await loadAlbums();
		} catch (e) {
			dialog.error = e.message;
		}
	}

	async function remove() {
		if (!confirm(`Supprimer l’album « ${album.name} » ? Les photos sont conservées.`)) return;
		await api('DELETE', `/albums/${album.id}`);
		go({ tab: 'albums' });
	}
</script>

<div class="library">
	<nav aria-label="Vues de la photothèque">
		<button class={{ active: tab === 'timeline' }} onclick={() => go({})}>Chronologie</button>
		<button class={{ active: tab === 'albums' }} onclick={() => go({ tab: 'albums' })}>Albums</button>
		<button class={{ active: tab === 'map' }} onclick={() => go({ tab: 'map' })}>Carte</button>
	</nav>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if tab === 'map'}
		<PhotoMap {space} {spaces} />
	{:else if tab === 'albums' && albumId}
		{#if album}
			<div class="bar">
				<button class="link" onclick={() => go({ tab: 'albums' })}>← Albums</button>
				{#if canWrite}
					<button onclick={() => (dialog = { id: album.id, name: album.name })}>Renommer</button>
					<button class="danger" onclick={remove}>Supprimer l’album</button>
				{/if}
			</div>
			{#key album.id}<Photos {space} {spaces} {admin} {album} />{/key}
		{/if}
	{:else if tab === 'albums'}
		{#if canWrite}<p><button class="primary" onclick={() => (dialog = { name: '' })}>Nouvel album</button></p>{/if}
		<div class="grid">
			{#each albums ?? [] as a (a.id)}
				<button class="album" onclick={() => go({ tab: 'albums', album: a.id })}>
					<span class="cover">{#if a.cover}<img src="/api/media/{a.cover}/thumb" alt="" />{/if}</span>
					<strong>{a.name}</strong>
					<span class="muted">{a.count} élément(s)</span>
				</button>
			{:else}
				{#if albums}<p class="muted">Aucun album. Créez-en un, puis ajoutez-y des photos depuis la chronologie.</p>{/if}
			{/each}
		</div>
	{:else}
		<Photos {space} {spaces} {admin} />
	{/if}
</div>

{#if dialog}
	<Modal title={dialog.id ? 'Renommer l’album' : 'Nouvel album'} onclose={() => (dialog = null)}>
		<form onsubmit={submit}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label="Nom" required autofocus bind:value={dialog.name} />
			<button class="primary">Valider</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{/if}

<style>
	.library {
		display: flex;
		flex-direction: column;
		height: calc(100dvh - 3rem);
	}
	@media (max-width: 45rem) {
		.library {
			height: calc(100dvh - 6rem);
		}
	}
	nav,
	.bar,
	form {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		margin-bottom: 0.7rem;
	}
	nav button.active {
		background: var(--accent-soft);
		color: var(--accent);
	}
	form input {
		flex: 1;
		min-width: 0;
	}
	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr));
		gap: 1rem;
		overflow-y: auto;
		align-content: start;
	}
	.album {
		display: flex;
		flex-direction: column;
		gap: 0.2rem;
		text-align: left;
		overflow-wrap: anywhere;
	}
	.cover {
		aspect-ratio: 1;
		background: var(--line);
		border-radius: 6px;
		overflow: hidden;
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
