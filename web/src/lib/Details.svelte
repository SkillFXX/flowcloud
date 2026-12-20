<script>
	// Panneau de droite : propriétés, accès, partages et historique d'un élément.
	import { Share2, X } from '@lucide/svelte';
	import { api, formatSize } from './api.js';
	import FileIcon from './FileIcon.svelte';
	import { display } from './people.svelte.js';

	let { space, path, name, version, canShare, onshare, onclose } = $props();
	let tab = $state('details');
	let info = $state(null);
	let shares = $state([]);
	let error = $state('');

	$effect(() => {
		version;
		const [s, p, sharing] = [space.id, path, canShare];
		info = null;
		shares = [];
		error = '';
		(async () => {
			const found = await api('GET', `/spaces/${s}/details?path=${encodeURIComponent(p)}`);
			const list = sharing ? await api('GET', `/spaces/${s}/shares?path=${encodeURIComponent(p)}`) : [];
			if (p !== path) return; // on a changé d'élément entre-temps
			info = found;
			shares = list;
		})().catch((e) => (error = e.message));
	});

	const roles = { viewer: 'Lecture', editor: 'Modification', manager: 'Responsable' };
	const rights = { viewer: 'Lire · Télécharger', editor: 'Lire · Créer · Modifier · Supprimer', manager: 'Lire · Créer · Modifier · Supprimer · Gérer les partages' };
	const when = (d) => new Date(d).toLocaleString('fr-FR', { dateStyle: 'medium', timeStyle: 'short' });
	const parent = $derived(path.split('/').slice(0, -1).join(' / '));

	function sentence(e) {
		const what = e.path === path ? '' : ` « ${e.path.split('/').pop()} »`;
		return (
			{
				created: `a créé${what || ' l’élément'}`,
				uploaded: `a envoyé${what || ' le fichier'}`,
				edited: `a modifié${what || ' le document'}`,
				moved: `a déplacé ou renommé${what || ' l’élément'} (avant : ${e.detail})`,
				trashed: `a mis${what || ' l’élément'} à la corbeille`,
				restored: `a restauré${what || ' l’élément'}`,
				shared: `a partagé${what} avec ${e.detail}`,
				'share-updated': `a modifié un partage${what}`,
				unshared: `a retiré un partage${what}`
			}[e.action] ?? e.action
		);
	}
</script>

<aside class="details" aria-label="Détails de {name}">
	<header>
		<FileIcon {name} dir={info?.dir} />
		<strong title={name}>{name}</strong>
		<button class="icon" aria-label="Fermer les détails" onclick={onclose}><X size={20} /></button>
	</header>
	<nav>
		<button class={{ active: tab === 'details' }} onclick={() => (tab = 'details')}>Détails</button>
		<button class={{ active: tab === 'activity' }} onclick={() => (tab = 'activity')}>Activité</button>
	</nav>
	<div class="body">
		{#if error}<p class="error">{error}</p>{/if}
		{#if info && tab === 'details'}
			<h3>Informations</h3>
			<dl>
				<dt>Type</dt>
				<dd>{info.dir ? 'Dossier' : `Fichier${name.includes('.') ? ' ' + name.split('.').pop().toUpperCase() : ''}`}</dd>
				<dt>Emplacement</dt>
				<dd>{space.name}{parent ? ' / ' + parent : ''}</dd>
				<dt>Taille</dt>
				<dd>{formatSize(info.size)} ({info.size.toLocaleString('fr-FR')} octets)</dd>
				{#if info.dir}
					<dt>Contenu</dt>
					<dd>{info.files} fichier(s), {info.folders} dossier(s)</dd>
				{/if}
				<dt>Modifié le</dt>
				<dd>{when(info.modified)}</dd>
				<dt>Mes droits</dt>
				<dd>{rights[info.role]}</dd>
			</dl>

			{#if info.access.length}
				<h3>Qui y a accès</h3>
				<ul>
					{#each info.access as m}<li><span>{display(m.username)}</span><span class="muted">{roles[m.role]}</span></li>{/each}
				</ul>
			{/if}

			{#if canShare}
				<h3>Partages</h3>
				<ul>
					{#each shares as s (s.id)}
						<li>
							<span>{s.target ? (s.group ? `Groupe ${s.target}` : display(s.target)) : 'Lien public'}{s.inherited ? ` (via « ${s.path} »)` : ''}</span>
							<span class={{ muted: true, error: s.state !== 'active' }}>{s.state !== 'active' ? 'Inactif' : s.canWrite ? 'Modification' : 'Lecture'}</span>
						</li>
					{:else}
						<li class="muted">Aucun partage.</li>
					{/each}
				</ul>
				<button onclick={onshare}><Share2 size={17} />Gérer les partages</button>
			{/if}
		{:else if info}
			<ul class="activity">
				{#each info.activity as e}
					<li>
						<span><b>{e.user ? display(e.user) : 'Quelqu’un'}</b> {sentence(e)}</span>
						<span class="muted">{when(e.at)}</span>
					</li>
				{:else}
					<li class="muted">Aucune activité enregistrée. Les changements faits directement sur le disque n’apparaissent pas ici.</li>
				{/each}
			</ul>
		{:else if !error}
			<p class="muted">Chargement…</p>
		{/if}
	</div>
</aside>

<style>
	.details {
		display: flex;
		flex-direction: column;
		width: 22rem;
		flex: none;
		min-height: 0;
		background: var(--panel);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		overflow-wrap: anywhere;
	}
	header {
		display: flex;
		align-items: center;
		gap: 0.7rem;
		padding: 0.6rem 0.6rem 0.6rem 1.1rem;
	}
	header strong {
		flex: 1;
		min-width: 0;
		font-weight: 500;
	}
	nav {
		display: grid;
		grid-template-columns: 1fr 1fr;
		border-bottom: 1px solid var(--line);
	}
	nav button {
		border: 0;
		border-bottom: 2px solid transparent;
		border-radius: 0;
	}
	nav button.active {
		color: var(--accent);
		border-bottom-color: var(--accent);
	}
	.body {
		padding: 0 1.1rem 1.1rem;
		overflow-y: auto;
	}
	h3 {
		font-size: 1rem;
		margin: 1.2rem 0 0.6rem;
	}
	dl {
		margin: 0;
	}
	dt {
		font-weight: 500;
		margin-top: 0.7rem;
	}
	dd {
		margin: 0.1rem 0 0;
		color: var(--muted);
	}
	ul {
		list-style: none;
		margin: 0 0 0.7rem;
		padding: 0;
	}
	li {
		display: flex;
		justify-content: space-between;
		gap: 0.8rem;
		padding: 0.3rem 0;
	}
	.activity li {
		flex-direction: column;
		gap: 0.1rem;
		padding: 0.6rem 0;
		border-bottom: 1px solid var(--line);
	}
	.activity .muted {
		font-size: 0.85rem;
	}
	@media (max-width: 70rem) {
		.details {
			position: fixed;
			z-index: 25;
			top: 0;
			right: 0;
			bottom: 0;
			width: min(24rem, 100vw);
			border-radius: 0;
			box-shadow: -8px 0 30px rgb(0 0 0 / 0.35);
		}
	}
</style>
