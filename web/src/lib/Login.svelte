<script>
	import { t } from './i18n.svelte.js';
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
		if (setup && password !== again) return (error = t('login.passwords_differ'));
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
		<h2>{setup ? t('login.welcome') : t('login.title')}</h2>
		{#if setup}<p class="muted">{t('login.first_use')}</p>{/if}
		{#if setup}<input type="text" placeholder={t('login.your_name')} autocomplete="name" maxlength="80" required bind:value={name} />{/if}
		<!-- À la connexion, un ancien compte sans adresse saisit encore son nom : pas de type « email ». -->
		<input type={setup ? 'email' : 'text'} inputmode="email" placeholder={t('common.email')} autocomplete="username" autocapitalize="none" required bind:value={email} />
		<input type="password" placeholder={t('common.password')} autocomplete={setup ? 'new-password' : 'current-password'} minlength={setup ? 10 : undefined} required bind:value={password} />
		{#if setup}
			<input type="password" placeholder={t('login.password_again')} autocomplete="new-password" required bind:value={again} />
			<p class="muted">{t('common.password_min')}</p>
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<button class="primary">{setup ? t('login.create_account') : t('login.sign_in')}</button>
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
