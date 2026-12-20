<script>
	import { t } from './i18n.svelte.js';
	// Traitement en arrière-plan : ce qui attend, et la part du processeur qu'il peut prendre.
	import { onMount } from 'svelte';
	import { RefreshCw } from '@lucide/svelte';
	import { api } from './api.js';

	let settings = $state(null);
	let queue = $state(null);
	let message = $state({ text: '', error: false });

	const languages = { fra: t('ocr.fra'), eng: t('ocr.eng'), deu: t('ocr.deu'), spa: t('ocr.spa'), ita: t('ocr.ita'), jpn: t('ocr.jpn') };
	const chosen = $derived(settings?.languages.split('+') ?? []);
	const toggle = (code, on) =>
		(settings.languages = Object.keys(languages).filter((l) => (l === code ? on : chosen.includes(l))).join('+'));

	async function reindex() {
		if (!confirm(t('processing.confirm_reindex'))) return;
		try {
			await api('POST', '/reindex');
			message = { text: t('processing.reindexed'), error: false };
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
			message = { text: t('processing.saved'), error: false };
		} catch (e) {
			fail(e);
		}
	}
</script>

{#if queue}
	<h3>{t('processing.queue')}</h3>
	<dl>
		<div><dt>{t('processing.photos')}</dt><dd>{queue.photos}</dd></div>
		<div><dt>{t('processing.videos')}</dt><dd>{queue.videos}</dd></div>
		<div><dt>{t('processing.documents')}</dt><dd>{queue.documents}</dd></div>
		<div><dt>{t('processing.failed')}</dt><dd>{queue.failed}</dd></div>
	</dl>
{/if}
{#if settings}
	<form onsubmit={save}>
		<h3>{t('processing.photos_videos')}</h3>
		<label class="field">{t('processing.workers')}
			<input type="number" min="1" max="16" required bind:value={settings.workers} />
		</label>
		<label class="field">{t('processing.threads')}
			<input type="number" min="1" max={settings.cores} required bind:value={settings.threads} />
			<span class="muted">
				{t('processing.cores_hint', { cores: settings.cores, used: Math.min(settings.cores, settings.workers * settings.threads) || 0 })}
			</span>
		</label>
		<label><input type="checkbox" bind:checked={settings.transcode} /> {t('processing.transcode')}</label>

		<h3>{t('processing.search')}</h3>
		<label><input type="checkbox" bind:checked={settings.content} /> {t('processing.read_content')}</label>
		<label><input type="checkbox" bind:checked={settings.ocr} disabled={!settings.content} /> {t('processing.ocr')}</label>
		<fieldset disabled={!settings.content || !settings.ocr}>
			<legend>{t('processing.ocr_languages')}</legend>
			{#each Object.entries(languages) as [code, name]}
				<label><input type="checkbox" checked={chosen.includes(code)} onchange={(e) => toggle(code, e.currentTarget.checked)} /> {name}</label>
			{/each}
		</fieldset>
		<label class="field">{t('processing.docs_parallel')}
			<select bind:value={settings.documents} disabled={!settings.content}>
				<option value={1}>{t('processing.docs_1')}</option>
				<option value={2}>{t('processing.docs_2')}</option>
			</select>
		</label>
		<button type="button" onclick={reindex}><RefreshCw size={17} />{t('processing.reindex')}</button>

		<h3>{t('processing.updates')}</h3>
		<label><input type="checkbox" bind:checked={settings.updateCheck} /> {t('processing.update_check')}</label>

		<p class="muted">{t('processing.disabled_hint')}</p>
		<button class="primary">{t('editor.save')}</button>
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
