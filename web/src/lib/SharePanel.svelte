<script>
	import { api } from './api.js';
	import ShareRow from './ShareRow.svelte';
	let { space, path, onchange } = $props();
	let shares = $state([]);
	let users = $state([]);
	let groups = $state([]);
	// to : « u:nom » pour une personne, « g:nom » pour un groupe
	let person = $state({ to: '', canWrite: false, expires: '' });
	let link = $state({ password: '', expires: '' });
	let error = $state('');

	async function load() {
		try {
			shares = await api('GET', `/spaces/${space.id}/shares?path=${encodeURIComponent(path)}`);
		} catch (e) {
			error = e.message;
		}
	}
	load();
	api('GET', '/usernames').then((u) => (users = u));
	api('GET', '/groupnames').then((g) => (groups = g));

	function shareWith(event) {
		const { to, canWrite, expires } = person;
		const target = to.startsWith('g:') ? { group: to.slice(2) } : { username: to.slice(2) };
		create(event, { ...target, canWrite, expires }, () => (person = { to: '', canWrite: false, expires: '' }));
	}

	async function changed() {
		await load();
		await onchange();
	}

	async function create(event, body, reset) {
		event.preventDefault();
		try {
			await api('POST', `/spaces/${space.id}/shares`, { path, ...body });
			error = '';
			reset();
			await changed();
		} catch (e) {
			error = e.message;
		}
	}
</script>

<div class="panel">
	<h3>Partages actuels</h3>
	{#each shares as share (share.id)}
		<ShareRow {share} manage={share.manage} onchange={changed} label={share.inherited ? `Via le dossier « ${share.path} »` : ''} />
	{:else}
		<p class="muted">Aucun partage : seuls les membres de « {space.name} » y ont accès.</p>
	{/each}

	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<h3>Partager avec une personne ou un groupe</h3>
	<form onsubmit={shareWith}>
		<select aria-label="Avec qui" required bind:value={person.to}>
			<option value="">Choisir…</option>
			<optgroup label="Personnes">
				{#each users as u}<option value="u:{u}">{u}</option>{/each}
			</optgroup>
			{#if groups.length}
				<optgroup label="Groupes">
					{#each groups as g}<option value="g:{g}">{g}</option>{/each}
				</optgroup>
			{/if}
		</select>
		<label><input type="checkbox" bind:checked={person.canWrite} /> Peut modifier</label>
		<button class="primary">Partager</button>
	</form>

	<h3>Créer un lien public</h3>
	<p class="muted">Toute personne ayant le lien pourra lire et télécharger.</p>
	<form onsubmit={(e) => create(e, link, () => (link = { password: '', expires: '' }))}>
		<input type="password" autocomplete="new-password" placeholder="Mot de passe (facultatif)" bind:value={link.password} />
		<label>Expire le <input type="date" bind:value={link.expires} /></label>
		<button class="primary">Créer le lien</button>
	</form>
</div>

<style>
	.panel {
		max-height: 70dvh;
		overflow: auto;
	}
	h3 {
		font-size: 0.95rem;
		margin: 1.1rem 0 0.4rem;
	}
	h3:first-child {
		margin-top: 0;
	}
	p {
		margin: 0.3rem 0;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
	}
</style>
