<script>
	import { EllipsisVertical, KeyRound, Plus, RefreshCw, ShieldCheck, ShieldOff, Trash2, UserCheck, UserPlus, UserX, Users, X } from '@lucide/svelte';
	import { api } from './api.js';
	import Menu from './Menu.svelte';
	import Modal from './Modal.svelte';

	let { me, onchange } = $props();
	let tab = $state('users');
	let users = $state([]);
	let groups = $state([]);
	let groupId = $state(0);
	let menu = $state(null);
	let dialog = $state(null);
	let message = $state({ text: '', error: false });
	const group = $derived(groups.find((g) => g.id === groupId) ?? groups[0]);
	const roles = { viewer: 'Lecture', editor: 'Modification', manager: 'Responsable' };

	async function load() {
		[users, groups] = await Promise.all([api('GET', '/users'), api('GET', '/groups')]);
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
		menu = {
			x: box.left,
			y: box.bottom,
			items: [
				{ label: 'Changer le mot de passe', icon: KeyRound, run: () => (dialog = { type: 'password', user, password: '' }) },
				user.admin
					? { label: 'Retirer les droits d’administration', icon: ShieldOff, run: () => update(user, { admin: false }, 'Droits retirés.') }
					: { label: 'Rendre administrateur', icon: ShieldCheck, run: () => update(user, { admin: true }, 'Droits accordés.') },
				user.disabled
					? { label: 'Réactiver le compte', icon: UserCheck, run: () => update(user, { disabled: false }, 'Compte réactivé.') }
					: { label: 'Désactiver le compte', icon: UserX, danger: true, run: () => update(user, { disabled: true }, 'Compte désactivé : ses fichiers sont conservés.') }
			]
		};
	}

	function submit(event) {
		event.preventDefault();
		if (dialog.type === 'password') {
			const { user, password } = dialog;
			return update(user, { password }, `Mot de passe de ${user.username} changé.`);
		}
		if (dialog.type === 'user') {
			const { username, password, admin } = dialog;
			return run(() => api('POST', '/users', { username: username.toLowerCase(), password, admin }), 'Compte créé.');
		}
		run(async () => (groupId = (await api('POST', '/groups', { name: dialog.name })).id), 'Groupe créé. Ajoutez-y des membres.');
	}

	const setMember = (username, role) => run(() => api('PUT', `/groups/${group.id}/members`, { username, role }));

	const setFolder = (kind, enabled) => run(() => api('PUT', `/groups/${group.id}/folders`, { kind, enabled }));

	function removeGroup() {
		if (confirm(`Supprimer le groupe « ${group.name} » ? Les partages faits avec lui seront coupés.`))
			run(() => api('DELETE', `/groups/${group.id}`), 'Groupe supprimé.');
	}
</script>

<h2>Administration</h2>
<nav aria-label="Rubriques">
	<button class={{ active: tab === 'users' }} onclick={() => (tab = 'users')}>Utilisateurs</button>
	<button class={{ active: tab === 'groups' }} onclick={() => (tab = 'groups')}>Groupes</button>
	<button class={{ active: tab === 'system' }} onclick={() => (tab = 'system')}>Maintenance</button>
</nav>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

{#if tab === 'users'}
	<p><button class="primary" onclick={() => (dialog = { type: 'user', username: '', password: '', admin: false })}><UserPlus size={18} />Nouveau compte</button></p>
	<ul class="rows">
		{#each users as user (user.id)}
			<li class={{ off: user.disabled }}>
				<span class="avatar" aria-hidden="true">{user.username[0].toUpperCase()}</span>
				<strong class="grow">{user.username}{user.username === me ? ' (vous)' : ''}</strong>
				{#if user.admin}<span class="badge">Administrateur</span>{/if}
				{#if user.disabled}<span class="badge">Désactivé</span>{/if}
				<span class="muted small">{groups.filter((g) => g.members.some((m) => m.username === user.username)).map((g) => g.name).join(', ')}</span>
				{#if user.username !== me}
					<button class="icon" aria-label="Actions sur {user.username}" onclick={(e) => userMenu(e, user)}><EllipsisVertical size={18} /></button>
				{:else}
					<span class="spacer"></span>
				{/if}
			</li>
		{/each}
	</ul>
{:else if tab === 'groups'}
	<p class="muted">Un groupe réunit des personnes. Il peut avoir un dossier partagé et une photothèque, et on peut partager un fichier avec lui.</p>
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
				<button class="danger" onclick={removeGroup}><Trash2 size={17} />Supprimer le groupe</button>
			</header>

			<h4>Ce que le groupe possède</h4>
			<label><input type="checkbox" checked={!!group.files} onchange={(e) => setFolder('files', e.currentTarget.checked)} /> Un dossier de fichiers partagé</label>
			<label><input type="checkbox" checked={!!group.photos} onchange={(e) => setFolder('photos', e.currentTarget.checked)} /> Une photothèque partagée</label>

			<h4>Membres</h4>
			<ul class="rows">
				{#each group.members as m (m.username)}
					<li>
						<span class="avatar" aria-hidden="true">{m.username[0].toUpperCase()}</span>
						<span class="grow">{m.username}</span>
						<select aria-label="Droits de {m.username}" value={m.role} onchange={(e) => setMember(m.username, e.currentTarget.value)}>
							{#each Object.entries(roles) as [value, label]}<option {value}>{label}</option>{/each}
						</select>
						<button class="icon" aria-label="Retirer {m.username}" title="Retirer du groupe" onclick={() => setMember(m.username, '')}><X size={18} /></button>
					</li>
				{:else}
					<li class="muted">Aucun membre : personne ne voit encore les dossiers de ce groupe.</li>
				{/each}
			</ul>
			<select
				aria-label="Ajouter un membre"
				onchange={(e) => {
					if (e.currentTarget.value) setMember(e.currentTarget.value, 'editor');
					e.currentTarget.value = '';
				}}
			>
				<option value="">+ Ajouter un membre…</option>
				{#each users.filter((u) => !group.members.some((m) => m.username === u.username)) as u}<option>{u.username}</option>{/each}
			</select>
			<p class="muted small">Lecture : voir et télécharger. Modification : ajouter, changer, supprimer. Responsable : en plus, gérer tous les partages du dossier.</p>
		</section>
	{:else}
		<p class="muted">Aucun groupe pour le moment.</p>
	{/if}
{:else}
	<p class="muted">Les fichiers déposés directement sur le disque sont détectés toutes les 10 minutes. Ce bouton le fait tout de suite.</p>
	<button onclick={() => run(() => api('POST', '/rescan'), 'Rescan lancé.')}><RefreshCw size={17} />Rescanner les fichiers du disque</button>
{/if}

{#if menu}<Menu {...menu} onclose={() => (menu = null)} />{/if}

{#if dialog}
	<Modal
		title={dialog.type === 'password' ? `Mot de passe de ${dialog.user.username}` : dialog.type === 'user' ? 'Nouveau compte' : 'Nouveau groupe'}
		onclose={() => (dialog = null)}
	>
		<form onsubmit={submit}>
			{#if dialog.type === 'group'}
				<!-- svelte-ignore a11y_autofocus -->
				<input type="text" placeholder="Nom du groupe (Famille, Asso…)" aria-label="Nom du groupe" required autofocus bind:value={dialog.name} />
			{:else}
				{#if dialog.type === 'user'}
					<input type="text" placeholder="Nom d'utilisateur" aria-label="Nom d'utilisateur" autocomplete="off" autocapitalize="none" required bind:value={dialog.username} />
				{/if}
				<input type="password" placeholder="Mot de passe (10 caractères min.)" aria-label="Mot de passe" autocomplete="new-password" minlength="10" required bind:value={dialog.password} />
				{#if dialog.type === 'user'}
					<label><input type="checkbox" bind:checked={dialog.admin} /> Administrateur</label>
				{:else}
					<p class="muted small">La personne sera déconnectée de tous ses appareils.</p>
				{/if}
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
	.avatar {
		display: grid;
		place-items: center;
		width: 2.2rem;
		height: 2.2rem;
		border-radius: 999px;
		background: var(--accent-soft);
		color: var(--accent);
		font-weight: 600;
	}
	.badge {
		font-size: 0.8rem;
		padding: 0.1rem 0.6rem;
		border-radius: 999px;
		border: 1px solid var(--line);
	}
	.off .avatar,
	.off strong {
		opacity: 0.5;
	}
	.small {
		font-size: 0.85rem;
	}
	.spacer {
		width: 2.4rem;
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
