<script>
	import { t } from './i18n.svelte.js';
	// Traitement en arrière-plan : ce qui attend, et la part du processeur qu'il peut prendre.
	import { onMount } from 'svelte';
	import { RefreshCw } from '@lucide/svelte';
	import { api } from './api.js';

	let settings = $state(null);
	let modules = $state({}); // état du service de chaque module, relevé à chaque rafraîchissement
	let initial = null;
	let models = $state([]);
	const presets = {
		ollama: 'http://ollama:11434/v1',
		gemini: 'https://generativelanguage.googleapis.com/v1beta/openai',
		openai: 'https://api.openai.com/v1',
		custom: ''
	};
	const providers = [['ollama', 'Ollama'], ['gemini', 'Google Gemini'], ['openai', 'OpenAI (ChatGPT)'], ['custom', t('module.ai_custom')]];
	// Le contenu des fichiers résumés part vers ce service : on le dit quand il n'est pas sur le réseau privé.
	const external = $derived.by(() => {
		try {
			const h = new URL(settings?.aiURL || '').hostname;
			return !(h === 'localhost' || !h.includes('.') || /^(127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(h) || h.endsWith('.local'));
		} catch {
			return false;
		}
	});
	function pickProvider(code) {
		const was = presets[settings.aiProvider];
		settings.aiProvider = code;
		if (!settings.aiURL || settings.aiURL === was) settings.aiURL = presets[code];
		models = [];
	}
	async function loadModels() {
		try {
			const { cores, turnstileSecretSet, aiKeySet, ...values } = settings;
			await api('PUT', '/settings', values);
			models = await api('GET', '/ai/models');
			if (settings.aiKey) {
				settings.aiKey = '';
				settings.aiKeySet = true;
			}
			message = { text: '', error: false };
		} catch (e) {
			fail(e);
		}
	}
	const photosOn = $derived(settings?.photos !== false);
	const contentOn = $derived(!!settings?.content && modules.content !== 'unconfigured');
	// Libellé de l'état : un module activé dont le service manque ou ne répond pas est indisponible.
	const states = { ok: t('module.ok'), unconfigured: t('module.unconfigured'), down: t('module.down') };
	const stateOf = (key) => states[modules[key]] ?? '';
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
			const { queue: q, modules: m, ...rest } = await api('GET', '/settings');
			queue = q;
			modules = m;
			// Ensuite, seuls la file et l'état des services sont rafraîchis : le formulaire en cours de saisie ne bouge pas.
			if (first) {
				rest.turnstileSecret = '';
				rest.aiKey = '';
				settings = rest;
				initial = { photos: rest.photos, office: rest.office, content: rest.content, webdav: rest.webdav, ai: rest.ai, draw: rest.draw };
			}
			first = false;
		};
		load().catch(fail);
		const timer = setInterval(() => load().catch(fail), 3000);
		return () => clearInterval(timer);
	});

	async function save(event) {
		event.preventDefault();
		const { cores, turnstileSecretSet, aiKeySet, ...values } = settings;
		try {
			await api('PUT', '/settings', values);
			message = { text: t('processing.saved'), error: false };
			// Les modules s'affichent d'après l'état au chargement : on recharge s'ils ont changé.
			if (['photos', 'office', 'content', 'webdav', 'ai', 'draw'].some((k) => values[k] !== initial[k])) setTimeout(() => location.reload(), 600);
		} catch (e) {
			fail(e);
		}
	}
</script>

{#if queue}
	<h3>{t('processing.queue')}</h3>
	<dl>
		{#if photosOn}
			<div><dt>{t('processing.photos')}</dt><dd>{queue.photos}</dd></div>
			<div><dt>{t('processing.videos')}</dt><dd>{queue.videos}</dd></div>
		{/if}
		{#if contentOn}<div><dt>{t('processing.documents')}</dt><dd>{queue.documents}</dd></div>{/if}
		<div><dt>{t('processing.failed')}</dt><dd>{queue.failed}</dd></div>
	</dl>
{/if}
{#if settings}
	<form onsubmit={save}>
		<h3>{t('module.title')}</h3>
		<div class="module">
			<label><input type="checkbox" bind:checked={settings.photos} /> {t('module.photos')}</label>
			{#if modules.photos && modules.photos !== 'ok'}<span class="muted">{stateOf('photos')}</span>{/if}
		</div>
		<div class="module">
			<label><input type="checkbox" bind:checked={settings.office} /> {t('module.office')}</label>
			{#if modules.office && modules.office !== 'ok'}<span class="muted">{stateOf('office')}</span>{/if}
		</div>
		<div class="module">
			<label><input type="checkbox" bind:checked={settings.content} /> {t('module.content')}</label>
			{#if modules.content && modules.content !== 'ok'}<span class="muted">{stateOf('content')}</span>{/if}
		</div>

		<div class="module">
			<label><input type="checkbox" bind:checked={settings.draw} /> {t('module.draw')}</label>
		</div>

		<div class="module">
			<label><input type="checkbox" bind:checked={settings.webdav} /> {t('module.webdav')}</label>
			{#if modules.webdav && modules.webdav !== 'ok'}<span class="muted">{stateOf('webdav')}</span>{/if}
		</div>

		<div class="module">
			<label><input type="checkbox" bind:checked={settings.turnstile} /> {t('module.turnstile')}</label>
			{#if modules.turnstile === 'unconfigured'}<span class="muted">{t('module.turnstile_keys')}</span>{/if}
		</div>
		{#if settings.turnstile}
			<label class="field">{t('module.turnstile_site')}
				<input type="text" autocomplete="off" bind:value={settings.turnstileSite} />
			</label>
			<label class="field">{t('module.turnstile_secret')}
				<input type="password" autocomplete="new-password" placeholder={settings.turnstileSecretSet ? t('module.turnstile_saved') : ''} bind:value={settings.turnstileSecret} />
			</label>
		{/if}

		<div class="module">
			<label><input type="checkbox" bind:checked={settings.ai} /> {t('module.ai')}</label>
			{#if modules.ai && modules.ai !== 'ok'}<span class="muted">{stateOf('ai')}</span>{/if}
		</div>
		{#if settings.ai}
			<label class="field">{t('module.ai_provider')}
				<select value={settings.aiProvider} onchange={(e) => pickProvider(e.currentTarget.value)}>
					{#each providers as [code, label]}<option value={code}>{label}</option>{/each}
				</select>
			</label>
			<label class="field">{t('module.ai_url')}
				<input type="url" autocomplete="off" bind:value={settings.aiURL} />
			</label>
			<label class="field">{t('module.ai_key')}
				<input type="password" autocomplete="new-password" placeholder={settings.aiKeySet ? t('module.turnstile_saved') : ''} bind:value={settings.aiKey} />
			</label>
			<label class="field">{t('module.ai_model')}
				<input type="text" list="ai-models" autocomplete="off" bind:value={settings.aiModel} />
				<datalist id="ai-models">{#each models as m}<option value={m}></option>{/each}</datalist>
			</label>
			<button type="button" onclick={loadModels}><RefreshCw size={17} />{t('module.ai_models')}</button>
			{#if external}<p class="muted">{t('module.ai_external')}</p>{/if}
		{/if}

		{#if photosOn}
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
		{/if}

		<h3>{t('processing.search')}</h3>
		{#if !contentOn}
		<p class="muted">{t('processing.content_off')}</p>
		{:else}
		<label><input type="checkbox" bind:checked={settings.ocr} /> {t('processing.ocr')}</label>
		<fieldset disabled={!settings.ocr}>
			<legend>{t('processing.ocr_languages')}</legend>
			{#each Object.entries(languages) as [code, name]}
				<label><input type="checkbox" checked={chosen.includes(code)} onchange={(e) => toggle(code, e.currentTarget.checked)} /> {name}</label>
			{/each}
		</fieldset>
		<label class="field">{t('processing.docs_parallel')}
			<select bind:value={settings.documents}>
				<option value={1}>{t('processing.docs_1')}</option>
				<option value={2}>{t('processing.docs_2')}</option>
			</select>
		</label>
		<button type="button" onclick={reindex}><RefreshCw size={17} />{t('processing.reindex')}</button>
		{/if}

		<h3>{t('processing.updates')}</h3>
		<label><input type="checkbox" bind:checked={settings.updateCheck} /> {t('processing.update_check')}</label>

		<button class="primary">{t('editor.save')}</button>
	</form>
{/if}
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

<style>
	.module {
		display: flex;
		flex-direction: column;
		gap: 0.15rem;
	}
	.module span {
		font-size: 0.85rem;
		padding-left: 1.6rem;
	}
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
