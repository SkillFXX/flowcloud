<script>
	import { t } from './i18n.svelte.js';
	import { EllipsisVertical, Pencil, Plus, RefreshCw, ShieldCheck, ShieldOff, Trash2, UserPlus, Users, X } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import { display, loadPeople } from './people.svelte.js';
	import Menu from './Menu.svelte';
	import Modal from './Modal.svelte';
	import Avatar from './Avatar.svelte';
	import UserEditor from './UserEditor.svelte';
	import Processing from './Processing.svelte';

	let { me, onchange } = $props();
	let tab = $state('users');
	let users = $state([]);
	let groups = $state([]);
	let groupId = $state(0);
	let menu = $state(null);
	let dialog = $state(null);
	let edited = $state(null); // compte dont la fiche est ouverte
	let message = $state({ text: '', error: false });
	const group = $derived(groups.find((g) => g.id === groupId) ?? groups[0]);

	async function load() {
		[users, groups] = await Promise.all([api('GET', '/users'), api('GET', '/groups'), loadPeople()]);
	}

	async function run(action, ok = '') {
		try {
			await action();
			message = { text: ok, error: false };
			dialog = null;
		} catch (e) {
			if (dialog) dialog.error = e.message;
			else message = { text: e.message, error: true };
		}
		await load().catch((e) => (message = { text: e.message, error: true }));
		await onchange();
	}
	load().catch((e) => (message = { text: e.message, error: true }));

	const update = (user, body, ok) => run(() => api('PUT', `/users/${user.id}`, body), ok);

	function userMenu(event, user) {
		const box = event.currentTarget.getBoundingClientRect();
		const items = [{ label: t('admin.manage_account'), icon: Pencil, run: () => (edited = user) }];
		if (user.username !== me) {
			items.push(
				user.admin
					? { label: t('admin.remove_admin'), icon: ShieldOff, run: () => update(user, { admin: false }, t('admin.rights_removed')) }
					: { label: t('admin.make_admin'), icon: ShieldCheck, run: () => update(user, { admin: true }, t('admin.rights_granted')) }
			);
		}
		menu = { x: box.left, y: box.bottom, items };
	}

	function submit(event) {
		event.preventDefault();
		if (dialog.type === 'user') {
			const { name, email, password, admin } = dialog;
			return run(() => api('POST', '/users', { name, email: email.trim(), password, admin }), t('admin.account_created'));
		}
		if (dialog.type === 'rename') return run(() => api('PUT', `/groups/${dialog.id}`, { name: dialog.name }), t('admin.group_renamed'));
		run(async () => (groupId = (await api('POST', '/groups', { name: dialog.name })).id), t('admin.group_created'));
	}

	const setMember = (username, remove = false) => run(() => api('PUT', `/groups/${group.id}/members`, { username, remove }));

	function removeGroup() {
		if (confirm(t('admin.confirm_delete_group', { name: group.name })))
			run(() => api('DELETE', `/groups/${group.id}`), t('admin.group_deleted'));
	}
</script>

<nav aria-label={t('admin.sections')}>
	<button class={{ active: tab === 'users' }} onclick={() => (tab = 'users')}>{t('admin.users')}</button>
	<button class={{ active: tab === 'groups' }} onclick={() => (tab = 'groups')}>{t('settings.groups')}</button>
	<button class={{ active: tab === 'system' }} onclick={() => (tab = 'system')}>{t('admin.maintenance')}</button>
</nav>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

{#if tab === 'users'}
	<p><button class="primary" onclick={() => (dialog = { type: 'user', name: '', email: '', password: '', admin: false })}><UserPlus size={18} />{t('admin.new_account')}</button></p>
	<ul class="rows">
		{#each users as user (user.id)}
			<li class={{ off: user.disabled }}>
				<Avatar username={user.username} size={2.2} />
				<span class="grow">
					<strong>{user.name || user.username}{user.username === me ? ' ' + t('admin.you') : ''}</strong>
					<span class="muted small">{user.email || t('admin.no_email', { name: user.username })}</span>
				</span>
				{#if user.admin}<span class="badge">{t('admin.administrator')}</span>{/if}
				{#if user.disabled}<span class="badge">{t('admin.disabled')}</span>{/if}
				<span class="muted small">{groups.filter((g) => g.members.includes(user.username)).map((g) => g.name).join(', ')}</span>
				<span class="muted small">{formatSize(user.used)}{user.quota ? ` / ${formatSize(user.quota)}` : ''}</span>
				<button class="icon" aria-label={t('files.actions_on', { name: user.name || user.username })} onclick={(e) => userMenu(e, user)}><EllipsisVertical size={18} /></button>
			</li>
		{/each}
	</ul>
{:else if tab === 'groups'}
	<p class="muted">{t('admin.groups_help')}</p>
	<div class="chips">
		{#each groups as g (g.id)}
			<button class={{ active: group?.id === g.id }} onclick={() => (groupId = g.id)}><Users size={17} />{g.name}</button>
		{/each}
		<button class="primary" onclick={() => (dialog = { type: 'group', name: '' })}><Plus size={18} />{t('admin.new_group')}</button>
	</div>

	{#if group}
		<section class="card">
			<header>
				<h3>{group.name}</h3>
				<div class="actions">
					<button onclick={() => (dialog = { type: 'rename', id: group.id, name: group.name })}><Pencil size={17} />{t('common.rename')}</button>
					<button class="danger" onclick={removeGroup}><Trash2 size={17} />{t('common.delete')}</button>
				</div>
			</header>

			<h4>{t('admin.members')}</h4>
			<ul class="rows">
				{#each group.members as name (name)}
					<li>
						<Avatar username={name} size={2.2} />
						<span class="grow">{display(name)}</span>
						<button class="icon" aria-label={t('admin.remove_named', { name: display(name) })} title={t('admin.remove_from_group')} onclick={() => setMember(name, true)}><X size={18} /></button>
					</li>
				{:else}
					<li class="muted">{t('admin.no_members')}</li>
				{/each}
			</ul>
			<select
				aria-label={t('admin.add_member')}
				onchange={(e) => {
					if (e.currentTarget.value) setMember(e.currentTarget.value);
					e.currentTarget.value = '';
				}}
			>
				<option value="">{t('admin.add_member_option')}</option>
				{#each users.filter((u) => !group.members.includes(u.username)) as u}<option value={u.username}>{display(u.username)}</option>{/each}
			</select>
		</section>
	{:else}
		<p class="muted">{t('admin.no_groups')}</p>
	{/if}
{:else}
	<p class="muted">{t('admin.rescan_help')}</p>
	<button onclick={() => run(() => api('POST', '/rescan'), t('admin.rescan_started'))}><RefreshCw size={17} />{t('admin.rescan')}</button>
	<Processing />
{/if}

{#if edited}
	<UserEditor
		account={edited}
		self={edited.username === me}
		onclose={() => (edited = null)}
		onchange={async () => {
			await load();
			await onchange();
		}}
	/>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

{#if dialog}
	<Modal
		title={dialog.type === 'user' ? t('admin.new_account') : dialog.type === 'rename' ? t('admin.rename_group') : t('admin.new_group')}
		onclose={() => (dialog = null)}
	>
		<form onsubmit={submit}>
			{#if dialog.type === 'group' || dialog.type === 'rename'}
				<!-- svelte-ignore a11y_autofocus -->
				<input type="text" placeholder={t('admin.group_placeholder')} aria-label={t('admin.group_name')} required autofocus bind:value={dialog.name} />
			{:else}
				<!-- svelte-ignore a11y_autofocus -->
				<input type="text" placeholder={t('common.name')} aria-label={t('common.name')} autocomplete="off" maxlength="80" required autofocus bind:value={dialog.name} />
				<input type="email" placeholder={t('common.email')} aria-label={t('common.email')} autocomplete="off" required bind:value={dialog.email} />
				<input type="password" placeholder={t('admin.password_placeholder')} aria-label={t('common.password')} autocomplete="new-password" minlength="10" required bind:value={dialog.password} />
				<label><input type="checkbox" bind:checked={dialog.admin} /> {t('admin.administrator')}</label>
			{/if}
			<button class="primary">{t('common.confirm')}</button>
			{#if dialog.error}<p class="error">{dialog.error}</p>{/if}
		</form>
	</Modal>
{/if}

<style>
	nav,
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem;
		margin-bottom: 1rem;
	}
	nav button {
		border: 0;
		border-radius: 999px;
	}
	button.active {
		background: var(--accent-soft);
		border-color: var(--accent);
		color: var(--accent);
	}
	.card {
		max-width: 44rem;
		padding: 0.4rem 1.2rem 1rem;
	}
	.card header {
		display: flex;
		flex-wrap: wrap;
		justify-content: space-between;
		align-items: center;
		gap: 0.6rem;
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	h4 {
		margin: 1rem 0 0.4rem;
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.25rem 0;
	}
	ul {
		max-width: 44rem;
	}
	.grow {
		flex: 1;
		min-width: 6rem;
	}
	.badge {
		font-size: 0.8rem;
		padding: 0.1rem 0.6rem;
		border-radius: 999px;
		border: 1px solid var(--line);
	}
	.grow {
		display: flex;
		flex-direction: column;
	}
	.off :global(.avatar),
	.off strong {
		opacity: 0.5;
	}
	.small {
		font-size: 0.85rem;
	}
	form {
		display: flex;
		flex-direction: column;
		gap: 0.7rem;
	}
	form p {
		margin: 0;
	}
</style>
