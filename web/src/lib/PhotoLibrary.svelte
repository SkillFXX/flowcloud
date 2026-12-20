<script>
	import { t } from './i18n.svelte.js';
	import { Calendar, FolderHeart, Map as MapIcon, ArrowLeft, Pencil, Trash2, Plus, Share2 } from '@lucide/svelte';
	import { api } from './api.js';
	import { display } from './people.svelte.js';
	import Photos from './Photos.svelte';
	import PhotoMap from './PhotoMap.svelte';
	import Modal from './Modal.svelte';

	let { space, spaces, tab, albumId, navigate, onshare } = $props();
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
		if (!confirm(t('album.confirm_delete', { name: album.name }))) return;
		await api('DELETE', `/albums/${album.id}`);
		go({ tab: 'albums' });
	}
</script>

<div class="library panel">
	<nav aria-label={t('photos.views')}>
		<button class={{ active: tab === 'timeline' }} onclick={() => go({})}><Calendar size={17} />{t('photos.timeline')}</button>
		<button class={{ active: tab === 'albums' }} onclick={() => go({ tab: 'albums' })}><FolderHeart size={17} />{t('album.albums')}</button>
		<button class={{ active: tab === 'map' }} onclick={() => go({ tab: 'map' })}><MapIcon size={17} />{t('photos.map')}</button>
		{#if space.gallery}
			{#if space.role === 'manager'}
				<button class="share" onclick={onshare}><Share2 size={17} />{t('common.share')}</button>
			{:else}
				<span class="muted owner">{t('photos.gallery_of', { name: display(space.owner) })}{space.role === 'viewer' ? ' · ' + t('photos.read_only') : ''}</span>
			{/if}
		{/if}
	</nav>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	{#if tab === 'map'}
		<PhotoMap {space} {spaces} />
	{:else if tab === 'albums' && albumId}
		{#if album}
			<div class="bar">
				<button class="link" onclick={() => go({ tab: 'albums' })}><ArrowLeft size={17} />{t('album.albums')}</button>
				{#if canWrite}
					<button onclick={() => (dialog = { id: album.id, name: album.name })}><Pencil size={17} />{t('common.rename')}</button>
					<button class="danger" onclick={remove}><Trash2 size={17} />{t('album.delete')}</button>
				{/if}
			</div>
			{#key album.id}<Photos {space} {spaces} {album} />{/key}
		{/if}
	{:else if tab === 'albums'}
		{#if canWrite}<p><button class="primary" onclick={() => (dialog = { name: '' })}><Plus size={18} />{t('album.new')}</button></p>{/if}
		<div class="grid">
			{#each albums ?? [] as a (a.id)}
				<button class="album" onclick={() => go({ tab: 'albums', album: a.id })}>
					<span class="cover">{#if a.cover}<img src="/api/media/{a.cover}/thumb" alt="" />{/if}</span>
					<strong>{a.name}</strong>
					<span class="muted">{t('memories.items', { count: a.count })}</span>
				</button>
			{:else}
				{#if albums}<p class="muted">{t('album.none')}</p>{/if}
			{/each}
		</div>
	{:else}
		<Photos {space} {spaces} />
	{/if}
</div>

{#if dialog}
	<Modal title={dialog.id ? t('album.rename') : t('album.new')} onclose={() => (dialog = null)}>
		<form onsubmit={submit}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" aria-label={t('common.name')} required autofocus bind:value={dialog.name} />
			<button class="primary">{t('common.confirm')}</button>
		</form>
		{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
	</Modal>
{/if}

<style>
	.library {
		display: flex;
		flex-direction: column;
		height: calc(100dvh - 5.6rem);
		flex: none;
		padding-top: 0.8rem;
	}
	@media (max-width: 45rem) {
		.library {
			height: calc(100dvh - 4.6rem);
			padding: 0.6rem;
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
	.share,
	.owner {
		margin-left: auto;
		align-self: center;
	}
	nav button {
		border: 0;
		border-radius: 999px;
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
