<script>
	import { t } from './i18n.svelte.js';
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
				if (!m) return (error = t('info.position_expected'));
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

<Modal title={t('info.title')} {onclose}>
	<form onsubmit={save}>
		<label>{t('info.date_time')} <input type="datetime-local" required bind:value={taken} /></label>
		<label>{t('info.position')} <input type="text" placeholder="43.6045, 1.4440" bind:value={position} /></label>
		<label>{t('viewer.description')} <textarea rows="3" maxlength="2000" bind:value={description}></textarea></label>
		<p class="muted">{t('info.written')}</p>
		{#if error}<p class="error">{error}</p>{/if}
		<button class="primary" disabled={saving}>{saving ? t('editor.saving') : t('editor.save')}</button>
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
