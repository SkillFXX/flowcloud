<script>
	// Traitement en arrière-plan : ce qui attend, et la part du processeur qu'il peut prendre.
	import { onMount } from 'svelte';
	import { api } from './api.js';

	let settings = $state(null);
	let queue = $state(null);
	let message = $state({ text: '', error: false });

	const fail = (e) => (message = { text: e.message, error: true });

	onMount(() => {
		let first = true;
		const load = async () => {
			const { queue: q, ...rest } = await api('GET', '/settings');
			queue = q;
			// Ensuite, seule la file est rafraîchie : le formulaire en cours de saisie ne bouge pas.
			if (first) settings = rest;
			first = false;
		};
		load().catch(fail);
		const timer = setInterval(() => load().catch(fail), 3000);
		return () => clearInterval(timer);
	});

	async function save(event) {
		event.preventDefault();
		const { workers, threads, transcode, content } = settings;
		try {
			await api('PUT', '/settings', { workers, threads, transcode, content });
			message = { text: 'Réglages enregistrés. Ils valent pour les prochains traitements.', error: false };
		} catch (e) {
			fail(e);
		}
	}
</script>

{#if queue}
	<h3>File d’attente</h3>
	<dl>
		<div><dt>Photos et vidéos à lire</dt><dd>{queue.photos}</dd></div>
		<div><dt>Vidéos à convertir</dt><dd>{queue.videos}</dd></div>
		<div><dt>Documents à analyser</dt><dd>{queue.documents}</dd></div>
		<div><dt>Échecs</dt><dd>{queue.failed}</dd></div>
	</dl>
{/if}
{#if settings}
	<h3>Traitement</h3>
	<form onsubmit={save}>
		<label class="field">Photos traitées en même temps
			<input type="number" min="1" max="16" required bind:value={settings.workers} />
		</label>
		<label class="field">Cœurs par tâche
			<input type="number" min="1" max={settings.cores} required bind:value={settings.threads} />
			<span class="muted">
				Ce serveur en a {settings.cores}. Photos et vidéos en occupent à peu près {Math.min(settings.cores, settings.workers * settings.threads) || 0}.
			</span>
		</label>
		<label><input type="checkbox" bind:checked={settings.transcode} /> Convertir les vidéos que le navigateur ne sait pas lire</label>
		<label><input type="checkbox" bind:checked={settings.content} /> Lire le contenu des documents pour la recherche (texte et OCR)</label>
		<p class="muted">Désactivés, ces traitements restent en attente : rien n’est perdu.</p>
		<button class="primary">Enregistrer</button>
	</form>
{/if}
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

<style>
	.field {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		width: 100%;
		font-weight: 500;
	}
	.field span {
		font-weight: 400;
		font-size: 0.85rem;
	}
	form {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.9rem;
		max-width: 32rem;
	}
	dl {
		display: flex;
		flex-wrap: wrap;
		gap: 1.5rem;
	}
	dt {
		color: var(--muted);
		font-size: 0.85rem;
	}
	dd {
		margin: 0;
		font-size: 1.3rem;
		font-weight: 500;
	}
	p {
		margin: 0;
	}
</style>
