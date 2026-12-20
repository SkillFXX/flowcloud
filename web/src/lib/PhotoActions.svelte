<script>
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
				progress = `${i + 1} sur ${ids.length}…`;
				await api('POST', `/media/${id}/transfer`, { space: target, move });
			}
		});
</script>

<Modal title={type === 'album' ? 'Ajouter à un album' : 'Vers « Mes photos » ou une galerie'} {onclose}>
	<div class="stack">
		{#if type === 'album'}
			{#each albums as a}<button onclick={() => add(a.id)}>{a.name}</button>{/each}
			<form onsubmit={create}>
				<input type="text" placeholder="Nouvel album" aria-label="Nom du nouvel album" required bind:value={name} />
				<button class="primary">Créer et ajouter</button>
			</form>
		{:else}
			{#if space.role !== 'viewer'}
				<label><input type="checkbox" bind:checked={move} /> Déplacer (retirer de « {space.name} »)</label>
			{/if}
			{#each targets as t}
				<button onclick={() => send(t.id)} disabled={!!progress && !error}>{move ? 'Déplacer' : 'Copier'} vers « {t.name} »</button>
			{:else}
				<p class="muted">Aucune galerie où ajouter. Créez-en une avec « Nouvelle galerie » dans la barre de gauche.</p>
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
