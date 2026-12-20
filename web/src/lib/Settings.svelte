<script>
	import { api } from './api.js';
	import { loadPeople } from './people.svelte.js';
	import Admin from './Admin.svelte';

	let { user, tab, navigate, onchange } = $props();
	let profile = $state(null);
	let password = $state({ current: '', next: '', again: '' });
	let profileMessage = $state({ text: '', error: false });
	let passwordMessage = $state({ text: '', error: false });

	api('GET', '/account').then((p) => (profile = p), (e) => (profileMessage = { text: e.message, error: true }));

	async function saveProfile(event) {
		event.preventDefault();
		try {
			await api('PUT', '/account', profile);
			await loadPeople();
			await onchange();
			profileMessage = { text: 'Profil enregistré.', error: false };
		} catch (e) {
			profileMessage = { text: e.message, error: true };
		}
	}

	async function savePassword(event) {
		event.preventDefault();
		if (password.next !== password.again) return (passwordMessage = { text: 'Les deux nouveaux mots de passe sont différents.', error: true });
		try {
			await api('PUT', '/account/password', { current: password.current, password: password.next });
			password = { current: '', next: '', again: '' };
			passwordMessage = { text: 'Mot de passe changé. Vos autres appareils ont été déconnectés.', error: false };
		} catch (e) {
			passwordMessage = { text: e.message, error: true };
		}
	}
</script>

<h2>Paramètres</h2>
{#if user.admin}
	<nav aria-label="Sections des paramètres">
		<button class={{ active: tab !== 'admin' }} onclick={() => navigate({ view: 'settings' })}>Mon compte</button>
		<button class={{ active: tab === 'admin' }} onclick={() => navigate({ view: 'settings', tab: 'admin' })}>Administration</button>
	</nav>
{/if}

{#if user.admin && tab === 'admin'}
	<Admin me={user.username} {onchange} />
{:else}
	<section>
		<h3>Profil</h3>
		{#if profile}
			<form onsubmit={saveProfile}>
				<label>Nom d'utilisateur (pour se connecter)<input type="text" value={user.username} disabled /></label>
				<label>Nom affiché<input type="text" maxlength="80" autocomplete="name" placeholder={user.username} bind:value={profile.name} /></label>
				<label>Adresse e-mail<input type="email" maxlength="200" autocomplete="email" bind:value={profile.email} /></label>
				<button class="primary">Enregistrer</button>
			</form>
		{/if}
		{#if profileMessage.text}<p class={{ error: profileMessage.error }} role="status">{profileMessage.text}</p>{/if}
	</section>

	<section>
		<h3>Mot de passe</h3>
		<form onsubmit={savePassword}>
			<label>Mot de passe actuel<input type="password" autocomplete="current-password" required bind:value={password.current} /></label>
			<label>Nouveau (10 caractères minimum)<input type="password" autocomplete="new-password" minlength="10" required bind:value={password.next} /></label>
			<label>Nouveau, une seconde fois<input type="password" autocomplete="new-password" required bind:value={password.again} /></label>
			<button class="primary">Changer le mot de passe</button>
		</form>
		{#if passwordMessage.text}<p class={{ error: passwordMessage.error }} role="status">{passwordMessage.text}</p>{/if}
	</section>
{/if}

<style>
	nav {
		display: flex;
		gap: 0.4rem;
		border-bottom: 1px solid var(--line);
		margin-bottom: 1rem;
	}
	nav button {
		border: 0;
		border-bottom: 2px solid transparent;
		border-radius: 0;
	}
	nav button.active {
		color: var(--accent);
		border-bottom-color: var(--accent);
	}
	section {
		max-width: 28rem;
		margin-bottom: 1.8rem;
	}
	form {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.8rem;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 0.3rem;
		align-self: stretch;
		font-weight: 500;
	}
	input {
		min-height: 2.6rem;
		background: var(--card);
		border: 1px solid var(--line);
		border-radius: 10px;
		padding: 0.45rem 0.8rem;
		font-weight: 400;
	}
	input:disabled {
		opacity: 0.6;
	}
</style>
