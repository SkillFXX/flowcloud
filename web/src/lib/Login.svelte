<script>
	import { api } from './api.js';
	let { setup, ondone } = $props();
	let username = $state('');
	let password = $state('');
	let error = $state('');

	async function submit(event) {
		event.preventDefault();
		error = '';
		try {
			await api('POST', setup ? '/setup' : '/login', { username: username.toLowerCase(), password });
			ondone();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<main>
	<form onsubmit={submit}>
		<h1>FlowCloud</h1>
		{#if setup}<p class="muted">Première utilisation : créez le compte administrateur.</p>{/if}
		<input type="text" placeholder="Nom d'utilisateur" autocomplete="username" autocapitalize="none" required bind:value={username} />
		<input type="password" placeholder="Mot de passe" autocomplete={setup ? 'new-password' : 'current-password'} required bind:value={password} />
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<button class="primary">{setup ? 'Créer le compte' : 'Se connecter'}</button>
	</form>
</main>

<style>
	main {
		min-height: 100dvh;
		display: grid;
		place-items: center;
		padding: 1rem;
	}
	form {
		width: min(21rem, 100%);
		display: flex;
		flex-direction: column;
		gap: 0.8rem;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: 16px;
		padding: 2rem;
	}
	h1 {
		margin: 0;
		text-align: center;
	}
	p {
		margin: 0;
	}
</style>
