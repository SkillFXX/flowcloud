<script>
	import { Link } from '@lucide/svelte';
	import { api, formatDate } from './api.js';
	import { directory, display, loadPeople } from './people.svelte.js';
	import PeoplePicker from './PeoplePicker.svelte';
	import AccessRow from './AccessRow.svelte';
	import ShareRow from './ShareRow.svelte';

	// me : on ne se propose pas à soi-même
	let { space, path, me, onchange } = $props();
	let shares = $state([]);
	let groups = $state([]);
	let error = $state('');

	const people = $derived(shares.filter((s) => s.target));
	const links = $derived(shares.filter((s) => !s.target));
	const states = {
		expired: 'Expiré',
		trashed: 'Suspendu : élément à la corbeille',
		broken: 'Rompu : élément remplacé ou disparu hors de FlowCloud',
		suspended: 'Suspendu : son auteur n’a plus le droit de partager'
	};

	async function load() {
		shares = await api('GET', `/spaces/${space.id}/shares?path=${encodeURIComponent(path)}`);
	}

	async function run(action) {
		try {
			await action();
			error = '';
		} catch (e) {
			error = e.message;
		}
		await load().catch((e) => (error = e.message));
		await onchange();
	}

	run(async () => {
		await loadPeople();
		groups = await api('GET', '/groupnames');
	});

	const create = (body) => run(() => api('POST', `/spaces/${space.id}/shares`, { path, ...body }));

	// La date d'expiration existante est conservée quand on change le droit.
	function expiry(share) {
		if (!share.expires) return '';
		const d = new Date(new Date(share.expires).getTime() - 1000);
		return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
	}

	const note = (s) =>
		[
			s.inherited ? `via le dossier « ${s.path} »` : '',
			s.expires ? `jusqu’au ${formatDate(new Date(s.expires).getTime() - 1000)}` : ''
		]
			.filter(Boolean)
			.join(' · ');
</script>

<div class="sharing">
	<PeoplePicker
		people={directory.people.filter((p) => p.username !== me)}
		{groups}
		exclude={people.filter((s) => !s.inherited).map((s) => `${s.group ? 'g' : 'u'}:${s.target}`)}
		onpick={(target) => create(target)}
	/>
	{#if error}<p class="error" role="alert">{error}</p>{/if}

	<h3>Personnes et groupes avec accès</h3>
	<ul>
		{#each people as s (s.id)}
			<AccessRow
				username={s.target}
				name={s.group ? s.target : display(s.target)}
				group={s.group}
				canWrite={s.canWrite}
				note={note(s)}
				problem={s.state === 'active' ? '' : states[s.state]}
				manage={s.manage}
				onright={(canWrite) => run(() => api('PUT', `/shares/${s.id}`, { canWrite, expires: expiry(s) }))}
				onremove={() => run(() => api('DELETE', `/shares/${s.id}`))}
			/>
			{#if s.state === 'broken' && s.manage}
				<li><button onclick={() => run(() => api('POST', `/shares/${s.id}/reactivate`))}>Réactiver</button></li>
			{/if}
		{:else}
			<li class="muted">Vous n’avez encore partagé avec personne.</li>
		{/each}
	</ul>

	<h3>Lien public</h3>
	{#each links as s (s.id)}
		<ShareRow share={s} manage={s.manage} onchange={() => run(async () => {})} label={s.inherited ? `Via le dossier « ${s.path} »` : ''} />
	{/each}
	<button onclick={() => create({})}><Link size={17} />Créer un lien public</button>
	<p class="muted small">Toute personne ayant le lien pourra lire et télécharger. « Modifier » ajoute un mot de passe ou une date de fin.</p>
</div>

<style>
	.sharing {
		min-height: 24rem;
		max-height: 70dvh;
		overflow: auto;
	}
	h3 {
		font-size: 0.95rem;
		margin: 1.2rem 0 0.3rem;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.small {
		font-size: 0.85rem;
	}
</style>
