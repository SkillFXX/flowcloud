<script>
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
		const items = [{ label: 'Gérer le compte', icon: Pencil, run: () => (edited = user) }];
		if (user.username !== me) {
			items.push(
				user.admin
					? { label: 'Retirer les droits d’administration', icon: ShieldOff, run: () => update(user, { admin: false }, 'Droits retirés.') }
					: { label: 'Rendre administrateur', icon: ShieldCheck, run: () => update(user, { admin: true }, 'Droits accordés.') }
			);
		}
		menu = { x: box.left, y: box.bottom, items };
	}

	function submit(event) {
		event.preventDefault();
		if (dialog.type === 'user') {
			const { name, email, password, admin } = dialog;
			return run(() => api('POST', '/users', { name, email: email.trim(), password, admin }), 'Compte créé.');
		}
		if (dialog.type === 'rename') return run(() => api('PUT', `/groups/${dialog.id}`, { name: dialog.name }), 'Groupe renommé.');
		run(async () => (groupId = (await api('POST', '/groups', { name: dialog.name })).id), 'Groupe créé. Ajoutez-y des membres.');
	}

	const setMember = (username, remove = false) => run(() => api('PUT', `/groups/${group.id}/members`, { username, remove }));

	function removeGroup() {
		if (confirm(`Supprimer le groupe « ${group.name} » ? Les dossiers et galeries partagés avec lui ne le seront plus.`))
			run(() => api('DELETE', `/groups/${group.id}`), 'Groupe supprimé.');
	}
</script>

<nav aria-label="Rubriques">
	<button class={{ active: tab === 'users' }} onclick={() => (tab = 'users')}>Utilisateurs</button>
	<button class={{ active: tab === 'groups' }} onclick={() => (tab = 'groups')}>Groupes</button>
	<button class={{ active: tab === 'system' }} onclick={() => (tab = 'system')}>Maintenance</button>
</nav>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

{#if tab === 'users'}
	<p><button class="primary" onclick={() => (dialog = { type: 'user', name: '', email: '', password: '', admin: false })}><UserPlus size={18} />Nouveau compte</button></p>
	<ul class="rows">
		{#each users as user (user.id)}
			<li class={{ off: user.disabled }}>
				<Avatar username={user.username} size={2.2} />
				<span class="grow">
					<strong>{user.name || user.username}{user.username === me ? ' (vous)' : ''}</strong>
					<span class="muted small">{user.email || `Sans adresse : se connecte avec « ${user.username} »`}</span>
				</span>
				{#if user.admin}<span class="badge">Administrateur</span>{/if}
				{#if user.disabled}<span class="badge">Désactivé</span>{/if}
				<span class="muted small">{groups.filter((g) => g.members.includes(user.username)).map((g) => g.name).join(', ')}</span>
				<span class="muted small">{formatSize(user.used)}{user.quota ? ` / ${formatSize(user.quota)}` : ''}</span>
				<button class="icon" aria-label="Actions sur {user.name || user.username}" onclick={(e) => userMenu(e, user)}><EllipsisVertical size={18} /></button>
			</li>
		{/each}
	</ul>
{:else if tab === 'groups'}
	<p class="muted">Un groupe est une liste de personnes. Chacun peut partager avec lui autant de dossiers et de galeries qu’il veut.</p>
	<div class="chips">
		{#each groups as g (g.id)}
			<button class={{ active: group?.id === g.id }} onclick={() => (groupId = g.id)}><Users size={17} />{g.name}</button>
		{/each}
		<button class="primary" onclick={() => (dialog = { type: 'group', name: '' })}><Plus size={18} />Nouveau groupe</button>
	</div>

	{#if group}
		<section class="card">
			<header>
				<h3>{group.name}</h3>
				<div class="actions">
					<button onclick={() => (dialog = { type: 'rename', id: group.id, name: group.name })}><Pencil size={17} />Renommer</button>
					<button class="danger" onclick={removeGroup}><Trash2 size={17} />Supprimer</button>
				</div>
			</header>

			<h4>Membres</h4>
			<ul class="rows">
				{#each group.members as name (name)}
					<li>
						<Avatar username={name} size={2.2} />
						<span class="grow">{display(name)}</span>
						<button class="icon" aria-label="Retirer {display(name)}" title="Retirer du groupe" onclick={() => setMember(name, true)}><X size={18} /></button>
					</li>
				{:else}
					<li class="muted">Aucun membre pour le moment.</li>
				{/each}
			</ul>
			<select
				aria-label="Ajouter un membre"
				onchange={(e) => {
					if (e.currentTarget.value) setMember(e.currentTarget.value);
					e.currentTarget.value = '';
				}}
			>
				<option value="">+ Ajouter un membre…</option>
				{#each users.filter((u) => !group.members.includes(u.username)) as u}<option value={u.username}>{display(u.username)}</option>{/each}
			</select>
		</section>
	{:else}
		<p class="muted">Aucun groupe pour le moment.</p>
	{/if}
{:else}
	<p class="muted">Les fichiers déposés directement sur le disque sont détectés toutes les 10 minutes. Ce bouton le fait tout de suite.</p>
	<button onclick={() => run(() => api('POST', '/rescan'), 'Rescan lancé.')}><RefreshCw size={17} />Rescanner les fichiers du disque</button>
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
		title={dialog.type === 'user' ? 'Nouveau compte' : dialog.type === 'rename' ? 'Renommer le groupe' : 'Nouveau groupe'}
		onclose={() => (dialog = null)}
	>
		<form onsubmit={submit}>
			{#if dialog.type === 'group' || dialog.type === 'rename'}
				<!-- svelte-ignore a11y_autofocus -->
				<input type="text" placeholder="Nom du groupe (Famille, Asso…)" aria-label="Nom du groupe" required autofocus bind:value={dialog.name} />
			{:else}
				<!-- svelte-ignore a11y_autofocus -->
				<input type="text" placeholder="Nom" aria-label="Nom" autocomplete="off" maxlength="80" required autofocus bind:value={dialog.name} />
				<input type="email" placeholder="Adresse e-mail" aria-label="Adresse e-mail" autocomplete="off" required bind:value={dialog.email} />
				<input type="password" placeholder="Mot de passe (10 caractères min.)" aria-label="Mot de passe" autocomplete="new-password" minlength="10" required bind:value={dialog.password} />
				<label><input type="checkbox" bind:checked={dialog.admin} /> Administrateur</label>
			{/if}
			<button class="primary">Valider</button>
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
