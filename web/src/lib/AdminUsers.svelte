<script>
	import { t } from './i18n.svelte.js';
	import { Pencil, UserPlus } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import { loadPeople } from './people.svelte.js';
	import Modal from './Modal.svelte';
	import Avatar from './Avatar.svelte';
	import UserEditor from './UserEditor.svelte';

	let { me, onchange } = $props();
	let users = $state([]);
	let groups = $state([]);
	let created = $state(null); // compte en cours de création
	let edited = $state(null); // compte dont la fiche est ouverte
	let error = $state('');

	const load = async () => ([users, groups] = await Promise.all([api('GET', '/users'), api('GET', '/groups'), loadPeople()]));
	load().catch((e) => (error = e.message));
	const refresh = async () => {
		await load();
		await onchange();
	};

	async function create(event) {
		event.preventDefault();
		try {
			const { name, email, password, admin } = created;
			await api('POST', '/users', { name, email: email.trim(), password, admin });
			created = null;
			await refresh();
		} catch (e) {
			if (created) created.error = e.message;
			else error = e.message;
		}
	}
	const groupsOf = (user) => groups.filter((g) => g.members.includes(user.username)).map((g) => g.name).join(', ');
</script>

<header>
	<h3>{t('admin.users')}</h3>
	<button class="primary" onclick={() => (created = { name: '', email: '', password: '', admin: false })}><UserPlus size={18} />{t('admin.new_account')}</button>
</header>
{#if error}<p class="error" role="alert">{error}</p>{/if}
<ul class="rows card">
	{#each users as user (user.id)}
		<li class={{ off: user.disabled }}>
			<Avatar username={user.username} size={2.4} />
			<span class="grow">
				<strong>{user.name || user.username}{user.username === me ? ' ' + t('admin.you') : ''}</strong>
				<span class="muted">{user.email || t('admin.no_email', { name: user.username })}</span>
				{#if groupsOf(user)}<span class="muted">{groupsOf(user)}</span>{/if}
			</span>
			{#if user.admin}<span class="badge on">{t('admin.administrator')}</span>{/if}
			{#if user.disabled}<span class="badge">{t('admin.disabled')}</span>{/if}
			<span class="muted">{formatSize(user.used)}{user.quota ? ` / ${formatSize(user.quota)}` : ''}</span>
			<button class="icon" title={t('admin.manage_account')} aria-label={t('files.actions_on', { name: user.name || user.username })} onclick={() => (edited = user)}><Pencil size={17} /></button>
		</li>
	{/each}
</ul>

{#if edited}
	<UserEditor account={edited} self={edited.username === me} onclose={() => (edited = null)} onchange={refresh} />
{/if}

{#if created}
	<Modal title={t('admin.new_account')} onclose={() => (created = null)}>
		<form onsubmit={create}>
			<!-- svelte-ignore a11y_autofocus -->
			<input type="text" placeholder={t('common.name')} aria-label={t('common.name')} autocomplete="off" maxlength="80" required autofocus bind:value={created.name} />
			<input type="email" placeholder={t('common.email')} aria-label={t('common.email')} autocomplete="off" required bind:value={created.email} />
			<input type="password" placeholder={t('admin.password_placeholder')} aria-label={t('common.password')} autocomplete="new-password" minlength="10" required bind:value={created.password} />
			<label><input type="checkbox" bind:checked={created.admin} /> {t('admin.administrator')}</label>
			<button class="primary">{t('common.confirm')}</button>
			{#if created.error}<p class="error" role="alert">{created.error}</p>{/if}
		</form>
	</Modal>
{/if}

<style>
	.rows {
		padding: 0.2rem 1rem;
	}
	.grow {
		flex: 1;
		min-width: 9rem;
		display: flex;
		flex-direction: column;
		overflow-wrap: anywhere;
	}
	.muted {
		font-size: 0.85rem;
	}
	.off :global(.avatar),
	.off strong {
		opacity: 0.5;
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
	}
	form p {
		margin: 0;
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.5rem;
	}
</style>
