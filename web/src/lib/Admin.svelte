<script>
	import { Folder, Image } from '@lucide/svelte';
	import { api } from './api.js';
	let { spaces, onchange } = $props();
	let users = $state([]);
	let account = $state({ username: '', password: '', admin: false });
	let teamName = $state('');
	let teamKind = $state('files');
	let team = $state(null);
	let members = $state([]);
	let newMember = $state({ username: '', role: 'editor' });
	let message = $state({ text: '', error: false });
	const teams = $derived(spaces.filter((s) => !s.personal && s.role === 'manager'));
	const roles = { viewer: 'Lecture', editor: 'Modification', manager: 'Gestion' };

	async function run(action, ok) {
		try {
			await action();
			message = { text: ok, error: false };
		} catch (e) {
			message = { text: e.message, error: true };
		}
	}
	const loadUsers = () => run(async () => (users = await api('GET', '/users')), '');
	loadUsers();

	const loadMembers = async () => (members = await api('GET', `/spaces/${team.id}/members`));

	function addUser(e) {
		e.preventDefault();
		run(async () => {
			await api('POST', '/users', { ...account, username: account.username.toLowerCase() });
			account = { username: '', password: '', admin: false };
			users = await api('GET', '/users');
			await onchange();
		}, 'Compte créé.');
	}

	function addTeam(e) {
		e.preventDefault();
		run(async () => {
			await api('POST', '/spaces', { name: teamName, kind: teamKind });
			teamName = '';
			await onchange();
		}, 'Espace créé.');
	}

	const setMember = (username, role) =>
		run(async () => {
			try {
				await api('PUT', `/spaces/${team.id}/members`, { username, role });
			} finally {
				await loadMembers();
				await onchange();
			}
		}, 'Membres mis à jour.');

	function choose(s) {
		team = s;
		members = [];
		run(loadMembers, '');
	}
</script>

<h2>Administration</h2>
<p>
	<button onclick={() => run(() => api('POST', '/rescan'), 'Rescan lancé.')}>Rescanner les fichiers du disque</button>
</p>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

<div class="card">
	<h3>Utilisateurs</h3>
	<p class="muted">{users.map((u) => u.username + (u.admin ? ' (admin)' : '')).join(', ')}</p>
	<form onsubmit={addUser}>
		<input type="text" placeholder="Nom d'utilisateur" autocomplete="off" autocapitalize="none" required bind:value={account.username} />
		<input type="password" placeholder="Mot de passe (10 min.)" autocomplete="new-password" required bind:value={account.password} />
		<label><input type="checkbox" bind:checked={account.admin} /> Administrateur</label>
		<button class="primary">Créer le compte</button>
	</form>
</div>

<div class="card">
	<h3>Espaces partagés</h3>
	<form onsubmit={addTeam}>
		<input type="text" placeholder="Nom de l'espace" required bind:value={teamName} />
		<select aria-label="Type" bind:value={teamKind}>
			<option value="files">Fichiers</option>
			<option value="photos">Photothèque</option>
		</select>
		<button class="primary">Créer</button>
	</form>
	<div class="row">
		{#each teams as s}<button class={{ primary: team?.id === s.id }} onclick={() => choose(s)}>{#if s.kind === 'photos'}<Image size={17} />{:else}<Folder size={17} />{/if}{s.name}</button>{/each}
	</div>
	{#if team}
		<h4>Membres de « {team.name} »</h4>
		{#each members as m}
			<div class="row">
				<span class="name">{m.username}</span>
				<select aria-label="Rôle de {m.username}" value={m.role} onchange={(e) => setMember(m.username, e.target.value)}>
					{#each Object.entries(roles) as [value, label]}<option {value}>{label}</option>{/each}
				</select>
				<button class="danger" onclick={() => setMember(m.username, '')}>Retirer</button>
			</div>
		{/each}
		<form onsubmit={(e) => (e.preventDefault(), setMember(newMember.username, newMember.role))}>
			<select aria-label="Utilisateur" required bind:value={newMember.username}>
				<option value="">Ajouter un membre…</option>
				{#each users.filter((u) => !members.some((m) => m.username === u.username)) as u}<option>{u.username}</option>{/each}
			</select>
			<select aria-label="Rôle" bind:value={newMember.role}>
				{#each Object.entries(roles) as [value, label]}<option {value}>{label}</option>{/each}
			</select>
			<button>Ajouter</button>
		</form>
	{/if}
</div>

<style>
	.card {
		padding: 0.2rem 1.2rem 0.8rem;
		margin-bottom: 1rem;
	}
	form,
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.6rem;
		margin: 0.6rem 0;
	}
	.name {
		min-width: 8rem;
	}
</style>
