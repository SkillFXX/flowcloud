<script>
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
		expired: 'Expiré',
		trashed: 'Suspendu : élément à la corbeille',
		broken: 'Rompu : élément remplacé ou disparu hors de FlowCloud',
		suspended: 'Suspendu : son auteur n’a plus le droit de partager'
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
		if (confirm('Supprimer ce partage ? L’accès sera coupé immédiatement.'))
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
			<strong>{share.target ? (share.group ? `Groupe ${share.target}` : display(share.target)) : 'Lien public'}</strong>
			<div class="muted small">
				{share.canWrite ? 'Modification' : 'Lecture'} · par {display(share.createdBy)}
				{#if share.hasPassword}· mot de passe{/if}
				{#if share.expires}· jusqu’au {formatDate(new Date(share.expires).getTime() - 1000)}{/if}
			</div>
			{#if share.state !== 'active'}<div class="error small">{states[share.state]}</div>{/if}
		</div>
		{#if manage}
			<div class="actions">
				{#if share.state === 'broken'}
					<button onclick={() => run(() => api('POST', `/shares/${share.id}/reactivate`))}>Réactiver</button>
				{/if}
				<button onclick={() => (editing ? (editing = false) : edit())}>Modifier</button>
				<button class="danger" onclick={remove}>Supprimer</button>
			</div>
		{/if}
	</div>
	{#if url && share.state === 'active'}
		<div class="link-row">
			<input type="text" readonly aria-label="Adresse du lien" value={url} onfocus={(e) => e.target.select()} />
			<button onclick={(e) => copy(e.currentTarget.previousElementSibling)}>{copied ? 'Copié' : 'Copier'}</button>
		</div>
	{/if}
	{#if editing}
		<form onsubmit={save}>
			{#if share.target}
				<label><input type="checkbox" bind:checked={form.canWrite} /> Peut modifier</label>
			{/if}
			<label>Expire le <input type="date" bind:value={form.expires} /></label>
			{#if !share.target}
				<input type="password" autocomplete="new-password" placeholder={share.hasPassword ? 'Nouveau mot de passe' : 'Mot de passe (facultatif)'} disabled={form.removePassword} bind:value={form.password} />
				{#if share.hasPassword}<label><input type="checkbox" bind:checked={form.removePassword} /> Retirer le mot de passe</label>{/if}
			{/if}
			<button class="primary">Enregistrer</button>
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
