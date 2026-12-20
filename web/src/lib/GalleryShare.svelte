<script>
	import { t } from './i18n.svelte.js';
	// Partage, nom et suppression d'une galerie, réservés à son auteur.
	import { api } from './api.js';
	import { directory, display, loadPeople } from './people.svelte.js';
	import PeoplePicker from './PeoplePicker.svelte';
	import AccessRow from './AccessRow.svelte';
	import Modal from './Modal.svelte';

	let { gallery, me, onclose, onchange, ondeleted } = $props();
	let shares = $state([]);
	let groups = $state([]);
	// svelte-ignore state_referenced_locally
	let name = $state(gallery.name);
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
		await loadPeople();
		groups = await api('GET', '/groupnames');
	});

	const set = (body) =>
		run(async () => {
			await api('PUT', `/galleries/${gallery.id}/shares`, body);
			await load();
		});
	const target = (s) => (s.group ? { group: s.target } : { username: s.target });

	function rename(event) {
		event.preventDefault();
		run(async () => {
			await api('PUT', `/galleries/${gallery.id}`, { name });
			await onchange();
		});
	}

	function remove() {
		if (!confirm(t('gallery.confirm_delete', { name: gallery.name }))) return;
		run(async () => {
			await api('DELETE', `/galleries/${gallery.id}`);
			onclose();
			await ondeleted();
		});
	}
</script>

<Modal title={t('gallery.title', { name: gallery.name })} {onclose}>
	<div class="body">
		<PeoplePicker
			people={directory.people.filter((p) => p.username !== me)}
			{groups}
			exclude={shares.map((s) => `${s.group ? 'g' : 'u'}:${s.target}`)}
			onpick={(found) => set({ ...found, canWrite: false })}
		/>

		<h3>{t('share.people_groups')}</h3>
		<ul>
			{#each shares as s (s.group + s.target)}
				<AccessRow
					username={s.target}
					name={s.group ? s.target : display(s.target)}
					group={s.group}
					canWrite={s.canWrite}
					onright={(canWrite) => set({ ...target(s), canWrite })}
					onremove={() => set({ ...target(s), remove: true })}
				/>
			{:else}
				<li class="muted">{t('gallery.only_you')}</li>
			{/each}
		</ul>

		<h3>{t('common.name')}</h3>
		<form onsubmit={rename}>
			<input type="text" aria-label={t('gallery.name_label')} required maxlength="100" bind:value={name} />
			<button>{t('common.rename')}</button>
		</form>

		{#if error}<p class="error" role="alert">{error}</p>{/if}
		<p><button class="danger" onclick={remove}>{t('gallery.delete')}</button></p>
	</div>
</Modal>

<style>
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.body {
		min-height: 24rem;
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
