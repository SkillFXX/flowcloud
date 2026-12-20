<script>
	import { api } from './api.js';
	import Modal from './Modal.svelte';

	let { item, onclose, ondone } = $props();
	// La fenêtre est recréée à chaque ouverture : la valeur initiale suffit.
	// svelte-ignore state_referenced_locally
	const original = $state.snapshot(item);
	const startTaken = original.taken.slice(0, 16);
	const startPosition = original.lat != null ? `${original.lat.toFixed(6)}, ${original.lon.toFixed(6)}` : '';
	let taken = $state(startTaken);
	let position = $state(startPosition);
	let description = $state(original.description);
	let error = $state('');
	let saving = $state(false);

	async function save(event) {
		event.preventDefault();
		// Seuls les champs modifiés sont écrits dans le fichier.
		const body = {};
		if (taken !== startTaken) body.taken = taken;
		if (description !== original.description) body.description = description;
		if (position.trim() !== startPosition) {
			body.position = true;
			if (position.trim()) {
				const m = position.trim().match(/^(-?\d+(?:\.\d+)?)\s*[,; ]\s*(-?\d+(?:\.\d+)?)$/);
				if (!m) return (error = 'Position attendue : « 43.6045, 1.4440 »');
				body.lat = Number(m[1]);
				body.lon = Number(m[2]);
			}
		}
		if (!Object.keys(body).length) return onclose();
		saving = true;
		try {
			await api('PUT', `/media/${original.id}/info`, body);
			await ondone('taken' in body);
			onclose();
		} catch (e) {
			error = e.message;
			saving = false;
		}
	}
</script>

<Modal title="Modifier les informations" {onclose}>
	<form onsubmit={save}>
		<label>Date et heure <input type="datetime-local" required bind:value={taken} /></label>
		<label>Position (latitude, longitude) <input type="text" placeholder="43.6045, 1.4440" bind:value={position} /></label>
		<label>Description <textarea rows="3" maxlength="2000" bind:value={description}></textarea></label>
		<p class="muted">Les changements sont écrits dans le fichier lui-même.</p>
		{#if error}<p class="error">{error}</p>{/if}
		<button class="primary" disabled={saving}>{saving ? 'Enregistrement…' : 'Enregistrer'}</button>
	</form>
</Modal>

<style>
	form,
	label {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
	}
	form {
		gap: 0.8rem;
	}
	p {
		margin: 0;
	}
	input,
	textarea {
		font: inherit;
		color: inherit;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 8px;
		padding: 0.5rem 0.7rem;
	}
</style>
