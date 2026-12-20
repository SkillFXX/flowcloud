<script>
	import { api } from './api.js';
	import Modal from './Modal.svelte';

	let { onclose } = $props();
	let current = $state('');
	let password = $state('');
	let confirmation = $state('');
	let error = $state('');
	let done = $state(false);

	async function save(event) {
		event.preventDefault();
		if (password !== confirmation) return (error = 'Les deux nouveaux mots de passe sont différents.');
		try {
			await api('PUT', '/account/password', { current, password });
			done = true;
		} catch (e) {
			error = e.message;
		}
	}
</script>

<Modal title="Changer mon mot de passe" {onclose}>
	{#if done}
		<p>Mot de passe changé. Vos autres appareils ont été déconnectés.</p>
		<button class="primary" onclick={onclose}>Fermer</button>
	{:else}
		<form onsubmit={save}>
			<input type="password" placeholder="Mot de passe actuel" aria-label="Mot de passe actuel" autocomplete="current-password" required bind:value={current} />
			<input type="password" placeholder="Nouveau (10 caractères min.)" aria-label="Nouveau mot de passe" autocomplete="new-password" minlength="10" required bind:value={password} />
			<input type="password" placeholder="Nouveau, une seconde fois" aria-label="Confirmation" autocomplete="new-password" required bind:value={confirmation} />
			{#if error}<p class="error" role="alert">{error}</p>{/if}
			<button class="primary">Enregistrer</button>
		</form>
	{/if}
</Modal>

<style>
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
	}
	p {
		margin: 0 0 0.8rem;
	}
</style>
