<script>
	import { t, spaceName } from './i18n.svelte.js';
	// Fenêtre « ajouter à un album » ou « copier/déplacer vers une autre photothèque ».
	import { api } from './api.js';
	import Modal from './Modal.svelte';

	let { type, ids, space, spaces, onclose, ondone } = $props();
	let albums = $state([]);
	let name = $state('');
	let move = $state(false);
	let error = $state('');
	let progress = $state('');
	const targets = $derived(spaces.filter((s) => s.kind === 'photos' && s.id !== space.id && s.role !== 'viewer'));

	$effect(() => {
		if (type === 'album') api('GET', `/spaces/${space.id}/albums`).then((a) => (albums = a), (e) => (error = e.message));
	});

	async function run(action) {
		try {
			await action();
			await ondone(type === 'transfer' && move);
			onclose();
		} catch (e) {
			error = e.message;
		}
	}

	const add = (albumId) => run(() => api('POST', `/albums/${albumId}/items`, { media: ids }));

	function create(event) {
		event.preventDefault();
		run(async () => {
			const { id } = await api('POST', `/spaces/${space.id}/albums`, { name });
			await api('POST', `/albums/${id}/items`, { media: ids });
		});
	}

	const send = (target) =>
		run(async () => {
			for (const [i, id] of ids.entries()) {
				progress = t('photos.progress', { n: i + 1, total: ids.length });
				await api('POST', `/media/${id}/transfer`, { space: target, move });
			}
		});
</script>

<Modal title={type === 'album' ? t('photos.add_to_album') : t('photos.to_gallery')} {onclose}>
	<div class="stack">
		{#if type === 'album'}
			{#each albums as a}<button onclick={() => add(a.id)}>{a.name}</button>{/each}
			<form onsubmit={create}>
				<input type="text" placeholder={t('album.new')} aria-label={t('album.new_name')} required bind:value={name} />
				<button class="primary">{t('album.create_add')}</button>
			</form>
		{:else}
			{#if space.role !== 'viewer'}
				<label><input type="checkbox" bind:checked={move} /> {t('photos.move_check', { name: spaceName(space.name) })}</label>
			{/if}
			{#each targets as target}
				<button onclick={() => send(target.id)} disabled={!!progress && !error}>{move ? t('photos.move_to', { name: spaceName(target.name) }) : t('photos.copy_to', { name: spaceName(target.name) })}</button>
			{:else}
				<p class="muted">{t('photos.no_gallery')}</p>
			{/each}
			{#if progress && !error}<p class="muted">{progress}</p>{/if}
		{/if}
		{#if error}<p class="error">{error}</p>{/if}
	</div>
</Modal>

<style>
	.stack {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
		max-height: 60dvh;
		overflow: auto;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	form input {
		flex: 1;
		min-width: 0;
	}
	p {
		margin: 0;
	}
</style>
