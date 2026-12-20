<script>
	import { t } from './i18n.svelte.js';
	import { api, formatDate } from './api.js';
	import { display } from './people.svelte.js';
	// share : partage renvoyé par l'API ; onchange recharge la liste.
	let { share, manage = true, onchange, label = '' } = $props();
	let editing = $state(false);
	let form = $state({});
	let error = $state('');
	let copied = $state(false);
	const url = $derived(share.token ? `${location.origin}/s/${share.token}` : '');
	const states = {
		expired: t('share.state_expired'),
		trashed: t('share.state_trashed'),
		broken: t('share.state_broken'),
		suspended: t('share.state_suspended')
	};

	// Jour d'expiration au format du champ date (le serveur renvoie le lendemain à minuit).
	function day(expires) {
		if (!expires) return '';
		const d = new Date(new Date(expires).getTime() - 1000);
		return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	}

	function edit() {
		form = { canWrite: share.canWrite, expires: day(share.expires), password: '', removePassword: false };
		error = '';
		editing = true;
	}

	async function run(action) {
		try {
			await action();
			error = '';
			editing = false;
			await onchange();
		} catch (e) {
			error = e.message;
		}
	}

	function save(event) {
		event.preventDefault();
		const body = { canWrite: form.canWrite, expires: form.expires };
		if (form.removePassword) body.password = '';
		else if (form.password) body.password = form.password;
		run(() => api('PUT', `/shares/${share.id}`, body));
	}

	function remove() {
		if (confirm(t('share.confirm_delete')))
			run(() => api('DELETE', `/shares/${share.id}`));
	}

	async function copy(input) {
		input.select();
		try {
			await navigator.clipboard.writeText(url);
			copied = true;
		} catch {
			// hors HTTPS, le navigateur refuse : le lien reste sélectionné
		}
	}
</script>

<div class="share">
	<div class="head">
		<div>
			{#if label}<div class="label">{label}</div>{/if}
			<strong>{share.target ? (share.group ? t('details.group', { name: share.target }) : display(share.target)) : t('share.public_link')}</strong>
			<div class="muted small">
				{share.canWrite ? t('share.can_edit') : t('share.can_read')} · {t('share.by', { name: display(share.createdBy) })}
				{#if share.hasPassword}· {t('share.password_word')}{/if}
				{#if share.expires}· {t('share.until', { date: formatDate(new Date(share.expires).getTime() - 1000) })}{/if}
			</div>
			{#if share.state !== 'active'}<div class="error small">{states[share.state]}</div>{/if}
		</div>
		{#if manage}
			<div class="actions">
				{#if share.state === 'broken'}
					<button onclick={() => run(() => api('POST', `/shares/${share.id}/reactivate`))}>{t('share.reactivate')}</button>
				{/if}
				<button onclick={() => (editing ? (editing = false) : edit())}>{t('common.edit')}</button>
				<button class="danger" onclick={remove}>{t('common.delete')}</button>
			</div>
		{/if}
	</div>
	{#if url && share.state === 'active'}
		<div class="link-row">
			<input type="text" readonly aria-label={t('share.link_address')} value={url} onfocus={(e) => e.target.select()} />
			<button onclick={(e) => copy(e.currentTarget.previousElementSibling)}>{copied ? t('share.copied') : t('files.copy')}</button>
		</div>
	{/if}
	{#if editing}
		<form onsubmit={save}>
			{#if share.target}
				<label><input type="checkbox" bind:checked={form.canWrite} /> {t('share.can_modify')}</label>
			{/if}
			<label>{t('share.expires_on')} <input type="date" bind:value={form.expires} /></label>
			{#if !share.target}
				<input type="password" autocomplete="new-password" placeholder={share.hasPassword ? t('settings.new_password') : t('share.password_optional')} disabled={form.removePassword} bind:value={form.password} />
				{#if share.hasPassword}<label><input type="checkbox" bind:checked={form.removePassword} /> {t('share.remove_password')}</label>{/if}
			{/if}
			<button class="primary">{t('editor.save')}</button>
		</form>
	{/if}
	{#if error}<p class="error small" role="alert">{error}</p>{/if}
</div>

<style>
	.share {
		padding: 0.7rem 0;
		border-bottom: 1px solid var(--line);
	}
	.head {
		display: flex;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 0.6rem;
	}
	.label {
		overflow-wrap: anywhere;
		margin-bottom: 0.2rem;
	}
	.small {
		font-size: 0.85rem;
	}
	.actions,
	.link-row,
	form {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
	.link-row,
	form {
		margin-top: 0.5rem;
	}
	.link-row input {
		flex: 1;
		min-width: 0;
	}
</style>
