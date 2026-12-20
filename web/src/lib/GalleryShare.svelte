<script>
	// Partage, nom et suppression d'une galerie, réservés à son auteur.
	import { Users, X } from '@lucide/svelte';
	import { api } from './api.js';
	import Modal from './Modal.svelte';

	let { gallery, onclose, onchange, ondeleted } = $props();
	let shares = $state([]);
	let users = $state([]);
	let groups = $state([]);
	// svelte-ignore state_referenced_locally
	let name = $state(gallery.name);
	let add = $state({ to: '', canWrite: true });
	let error = $state('');

	async function run(action) {
		try {
			await action();
			error = '';
		} catch (e) {
			error = e.message;
		}
	}
	const load = async () => (shares = await api('GET', `/galleries/${gallery.id}/shares`));
	run(async () => {
		await load();
		[users, groups] = await Promise.all([api('GET', '/usernames'), api('GET', '/groupnames')]);
	});

	const set = (body) =>
		run(async () => {
			await api('PUT', `/galleries/${gallery.id}/shares`, body);
			await load();
		});
	const target = (s) => (s.group ? { group: s.target } : { username: s.target });

	function share(event) {
		event.preventDefault();
		const value = add.to.slice(2);
		set({ ...(add.to.startsWith('g:') ? { group: value } : { username: value }), canWrite: add.canWrite });
		add = { to: '', canWrite: add.canWrite };
	}

	function rename(event) {
		event.preventDefault();
		run(async () => {
			await api('PUT', `/galleries/${gallery.id}`, { name });
			await onchange();
		});
	}

	function remove() {
		if (!confirm(`Supprimer la galerie « ${gallery.name} » ?`)) return;
		run(async () => {
			await api('DELETE', `/galleries/${gallery.id}`);
			onclose();
			await ondeleted();
		});
	}
</script>

<Modal title={`Galerie « ${gallery.name} »`} {onclose}>
	<div class="body">
		<h3>Partagée avec</h3>
		<ul class="rows">
			{#each shares as s (s.group + s.target)}
				<li>
					<span class="grow">{#if s.group}<Users size={16} /> Groupe {/if}{s.target}</span>
					<select aria-label="Droits de {s.target}" value={s.canWrite ? 'w' : 'r'} onchange={(e) => set({ ...target(s), canWrite: e.currentTarget.value === 'w' })}>
						<option value="r">Voir seulement</option>
						<option value="w">Ajouter et modifier</option>
					</select>
					<button class="icon" aria-label="Retirer {s.target}" title="Retirer" onclick={() => set({ ...target(s), remove: true })}><X size={18} /></button>
				</li>
			{:else}
				<li class="muted">Personne : vous êtes seul à la voir.</li>
			{/each}
		</ul>

		<form onsubmit={share}>
			<select aria-label="Avec qui" required bind:value={add.to}>
				<option value="">Ajouter une personne ou un groupe…</option>
				<optgroup label="Personnes">
					{#each users as u}<option value="u:{u}">{u}</option>{/each}
				</optgroup>
				{#if groups.length}
					<optgroup label="Groupes">
						{#each groups as g}<option value="g:{g}">{g}</option>{/each}
					</optgroup>
				{/if}
			</select>
			<label><input type="checkbox" bind:checked={add.canWrite} /> Peut ajouter des photos</label>
			<button class="primary">Partager</button>
		</form>

		<h3>Nom</h3>
		<form onsubmit={rename}>
			<input type="text" aria-label="Nom de la galerie" required maxlength="100" bind:value={name} />
			<button>Renommer</button>
		</form>

		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<p><button class="danger" onclick={remove}>Supprimer la galerie</button></p>
	</div>
</Modal>

<style>
	.body {
		max-height: 70dvh;
		overflow: auto;
	}
	h3 {
		font-size: 0.95rem;
		margin: 1rem 0 0.4rem;
	}
	h3:first-child {
		margin-top: 0;
	}
	.grow {
		flex: 1;
		min-width: 6rem;
	}
	form {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.5rem;
		margin-top: 0.5rem;
	}
	form input[type='text'] {
		flex: 1;
		min-width: 0;
	}
</style>
