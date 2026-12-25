<script>
	import { t } from './i18n.svelte.js';
	// Fiche d'un compte vue par l'administrateur.
	import { api, formatSize } from './api.js';
	import Modal from './Modal.svelte';

	const GB = 1024 ** 3;
	let { account, self, onclose, onchange } = $props();
	// svelte-ignore state_referenced_locally
	let form = $state({ name: account.name, email: account.email, quota: account.quota ? +(account.quota / GB).toFixed(2) : null, password: '', admin: account.admin });
	let error = $state('');

	async function run(action) {
		try {
			await action();
			await onchange();
			onclose();
		} catch (e) {
			error = e.message;
		}
	}

	function save(event) {
		event.preventDefault();
		run(async () => {
			await api('PUT', `/users/${account.id}/profile`, { name: form.name, email: form.email, quota: Math.round((form.quota || 0) * GB) });
			if (form.admin !== account.admin) await api('PUT', `/users/${account.id}`, { admin: form.admin });
			if (form.password) await api('PUT', `/users/${account.id}`, { password: form.password });
		});
	}
</script>

<Modal title={t('admin.account_title', { name: account.name || account.username })} {onclose}>
	<form onsubmit={save}>
		<label>{t('settings.display_name')}<input type="text" maxlength="80" placeholder={account.username} bind:value={form.name} /></label>
		<label>{t('common.email')}<input type="email" maxlength="200" required={!!account.email} bind:value={form.email} /></label>
		<label>{t('admin.quota')}
			<input type="number" min="0" step="any" placeholder={t('admin.no_limit')} bind:value={form.quota} />
			<span class="muted">{t('admin.quota_hint', { used: formatSize(account.used) })}</span>
		</label>
		{#if !self}
			<label>{t('settings.new_password')}<input type="password" minlength="10" autocomplete="new-password" placeholder={t('admin.unchanged')} bind:value={form.password} /></label>
			<label class="check"><input type="checkbox" role="switch" bind:checked={form.admin} /> {t('admin.administrator')}</label>
		{/if}
		<button class="primary">{t('editor.save')}</button>
		{#if !self}
			<button type="button" class={{ danger: !account.disabled }} onclick={() => run(() => api('PUT', `/users/${account.id}`, { disabled: !account.disabled }))}>
				{account.disabled ? t('admin.enable') : t('admin.disable')}
			</button>
		{/if}
		{#if error}<p class="error" role="alert">{error}</p>{/if}
	</form>
</Modal>

<style>
	form,
	label {
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
	}
	form {
		gap: 0.9rem;
		max-height: 70dvh;
		overflow: auto;
	}
	label {
		font-weight: 500;
	}
	.check {
		flex-direction: row;
		align-items: center;
		gap: 0.7rem;
	}
	span {
		font-weight: 400;
		font-size: 0.85rem;
	}
</style>
