<script>
	// Traitement en arrière-plan : ce qui attend, et la part du processeur qu'il peut prendre.
	import { onMount } from 'svelte';
	import { RefreshCw } from '@lucide/svelte';
	import { api } from './api.js';

	let settings = $state(null);
	let queue = $state(null);
	let message = $state({ text: '', error: false });

	const languages = { fra: 'Français', eng: 'Anglais', deu: 'Allemand', spa: 'Espagnol', ita: 'Italien', jpn: 'Japonais' };
	const chosen = $derived(settings?.languages.split('+') ?? []);
	const toggle = (code, on) =>
		(settings.languages = Object.keys(languages).filter((l) => (l === code ? on : chosen.includes(l))).join('+'));

	async function reindex() {
		if (!confirm('Refaire l’analyse de tous les documents ? Cela peut prendre longtemps.')) return;
		try {
			await api('POST', '/reindex');
			message = { text: 'Les documents sont de nouveau dans la file d’attente.', error: false };
		} catch (e) {
			fail(e);
		}
	}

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
		const { cores, ...values } = settings;
		try {
			await api('PUT', '/settings', values);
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
	<form onsubmit={save}>
		<h3>Photos et vidéos</h3>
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

		<h3>Recherche dans les documents</h3>
		<label><input type="checkbox" bind:checked={settings.content} /> Lire le contenu des documents</label>
		<label><input type="checkbox" bind:checked={settings.ocr} disabled={!settings.content} /> Reconnaître le texte des images et des PDF numérisés (OCR)</label>
		<fieldset disabled={!settings.content || !settings.ocr}>
			<legend>Langues de l’OCR</legend>
			{#each Object.entries(languages) as [code, name]}
				<label><input type="checkbox" checked={chosen.includes(code)} onchange={(e) => toggle(code, e.currentTarget.checked)} /> {name}</label>
			{/each}
		</fieldset>
		<label class="field">Documents analysés en même temps
			<select bind:value={settings.documents} disabled={!settings.content}>
				<option value={1}>1 (un cœur, environ 400 Mo de mémoire)</option>
				<option value={2}>2 (deux cœurs, environ 900 Mo)</option>
			</select>
		</label>
		<button type="button" onclick={reindex}><RefreshCw size={17} />Réanalyser tous les documents</button>

		<h3>Mises à jour</h3>
		<label><input type="checkbox" bind:checked={settings.updateCheck} /> Me prévenir des mises à jour (interroge GitHub toutes les six heures)</label>

		<p class="muted">Les traitements désactivés restent en attente : rien n’est perdu.</p>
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
	fieldset {
		display: flex;
		flex-wrap: wrap;
		gap: 0.6rem 1.2rem;
		width: 100%;
		margin: 0;
		border: 1px solid var(--line);
		border-radius: 10px;
	}
	fieldset:disabled {
		opacity: 0.5;
	}
	h3 {
		margin: 0.6rem 0 0;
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
