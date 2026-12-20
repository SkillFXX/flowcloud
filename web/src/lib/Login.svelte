<script>
	import { api } from './api.js';
	import Logo from './Logo.svelte';
	let { setup, ondone } = $props();
	let email = $state('');
	let name = $state('');
	let password = $state('');
	let again = $state('');
	let error = $state('');

	async function submit(event) {
		event.preventDefault();
		error = '';
		if (setup && password !== again) return (error = 'Les deux mots de passe sont différents.');
		try {
			await api('POST', setup ? '/setup' : '/login', { email: email.trim(), name, password });
			ondone();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<main>
	<form onsubmit={submit}>
		<h1><Logo size={44} /></h1>
		<h2>{setup ? 'Bienvenue' : 'Connectez-vous à votre compte'}</h2>
		{#if setup}<p class="muted">Première utilisation : créez le compte administrateur.</p>{/if}
		{#if setup}<input type="text" placeholder="Votre nom" autocomplete="name" maxlength="80" required bind:value={name} />{/if}
		<!-- À la connexion, un ancien compte sans adresse saisit encore son nom : pas de type « email ». -->
		<input type={setup ? 'email' : 'text'} inputmode="email" placeholder="Adresse e-mail" autocomplete="username" autocapitalize="none" required bind:value={email} />
		<input type="password" placeholder="Mot de passe" autocomplete={setup ? 'new-password' : 'current-password'} minlength={setup ? 10 : undefined} required bind:value={password} />
		{#if setup}
			<input type="password" placeholder="Mot de passe, une seconde fois" autocomplete="new-password" required bind:value={again} />
			<p class="muted">10 caractères minimum.</p>
		{/if}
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
		width: min(26rem, 100%);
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
		text-align: left;
	}
	h2 {
		margin: 0.4rem 0;
		font-size: 1.2rem;
	}
	input {
		min-height: 3.2rem !important;
	}
	p {
		margin: 0;
	}
</style>
