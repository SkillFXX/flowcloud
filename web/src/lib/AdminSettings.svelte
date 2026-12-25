<script>
	import { t } from './i18n.svelte.js';
	// Les réglages d'une rubrique. `settings` est commun à toutes : Admin.svelte l'enregistre.
	import { Mail, RefreshCw } from '@lucide/svelte';
	import { api, formatDate } from './api.js';
	import ModuleCard from './ModuleCard.svelte';
	import UpdateNotice from './UpdateNotice.svelte';

	let { section, settings, modules, services, queue, save, notify } = $props();
	let models = $state([]);
	let version = $state(null);
	$effect(() => {
		if (section === 'updates' && !version) api('GET', '/update').then((v) => (version = v), () => {});
	});
	const presets = {
		ollama: 'http://ollama:11434/v1',
		gemini: 'https://generativelanguage.googleapis.com/v1beta/openai',
		openai: 'https://api.openai.com/v1',
		custom: ''
	};
	// Modèles qui comprennent le français, un par fournisseur.
	const embedModels = { ollama: 'bge-m3', gemini: 'gemini-embedding-001', openai: 'text-embedding-3-small', custom: '' };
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
		if (settings.aiEmbedModel === embedModels[settings.aiProvider]) settings.aiEmbedModel = settings.aiSearch ? embedModels[code] : '';
		settings.aiProvider = code;
		if (!settings.aiURL || settings.aiURL === was) settings.aiURL = presets[code];
		models = [];
	}
	// Ces deux actions utilisent les réglages enregistrés : on enregistre d'abord.
	const loadModels = () => save(async () => (models = await api('GET', '/ai/models')));
	const testMail = () => save(() => api('POST', '/mail/test'), t('module.mail_sent'));

	const localOffice = `http://${location.hostname}:8091`; // port d'OnlyOffice dans compose.yaml

	const spans = (now) => [...new Set([7, 30, 90, 365, 0, now])];
	const languages = { fra: t('ocr.fra'), eng: t('ocr.eng'), deu: t('ocr.deu'), spa: t('ocr.spa'), ita: t('ocr.ita'), jpn: t('ocr.jpn') };
	const chosen = $derived(settings.languages.split('+'));
	const toggle = (code, on) =>
		(settings.languages = Object.keys(languages).filter((l) => (l === code ? on : chosen.includes(l))).join('+'));

	async function run(action, done) {
		try {
			await action();
			notify(done);
		} catch (e) {
			notify(e.message, true);
		}
	}
	const reindex = () => confirm(t('processing.confirm_reindex')) && run(() => api('POST', '/reindex'), t('processing.reindexed'));
	const rescan = () => run(() => api('POST', '/rescan'), t('admin.rescan_started'));
</script>

{#if section === 'documents'}
	<ModuleCard title={t('module.office')} bind:on={settings.office} state={modules.office} running={services.includes('onlyoffice') ? 'OnlyOffice' : ''}>
		<label class="setting"><span>{t('module.office_url')}</span><input type="url" autocomplete="off" bind:value={settings.officeURL} /></label>
		{#if !settings.officeURL && location.protocol === 'http:'}
			<div class="setting"><span></span><button type="button" onclick={() => (settings.officeURL = localOffice)}>{t('module.use', { value: localOffice })}</button></div>
		{:else if location.protocol === 'https:' && !settings.officeURL.startsWith('https:')}
			<p class="muted">{t('module.office_https')}</p>
		{/if}
	</ModuleCard>
	<ModuleCard title={t('module.draw')} bind:on={settings.draw} state={modules.draw} />
{:else if section === 'search'}
	<ModuleCard title={t('module.content')} bind:on={settings.content} state={modules.content} running={services.includes('tika') ? 'Tika' : ''}>
		<label class="setting"><span>{t('processing.ocr')}</span><input type="checkbox" role="switch" bind:checked={settings.ocr} /></label>
		{#if settings.ocr}
			<div class="setting">
				<span>{t('processing.ocr_languages')}</span>
				<div class="many">
					{#each Object.entries(languages) as [code, name] (code)}
						<label><input type="checkbox" checked={chosen.includes(code)} onchange={(e) => toggle(code, e.currentTarget.checked)} /> {name}</label>
					{/each}
				</div>
			</div>
		{/if}
		<label class="setting"><span>{t('processing.docs_parallel')}</span>
			<select bind:value={settings.documents}>
				<option value={1}>{t('processing.docs_1')}</option>
				<option value={2}>{t('processing.docs_2')}</option>
			</select>
		</label>
		<div class="setting">
			<span>{t('processing.documents')} <span class="muted">{queue.documents}{queue.failed ? ` · ${t('processing.failed')} ${queue.failed}` : ''}</span></span>
			<button type="button" onclick={reindex}><RefreshCw size={17} />{t('processing.reindex')}</button>
		</div>
	</ModuleCard>
{:else if section === 'ai'}
	<ModuleCard title={t('module.ai')} bind:on={settings.ai} state={modules.ai} running={services.includes('ollama') ? 'Ollama' : ''}>
		<label class="setting"><span>{t('module.ai_provider')}</span>
			<select value={settings.aiProvider} onchange={(e) => pickProvider(e.currentTarget.value)}>
				{#each providers as [code, label] (code)}<option value={code}>{label}</option>{/each}
			</select>
		</label>
		<label class="setting"><span>{t('module.ai_url')}</span><input type="url" autocomplete="off" bind:value={settings.aiURL} /></label>
		{#if settings.aiURL === presets.ollama && !services.includes('ollama')}<p class="muted">Ollama : {t('module.install')} <code>./install.sh</code></p>{/if}
		<label class="setting"><span>{t('module.ai_key')}</span>
			<input type="password" autocomplete="new-password" placeholder={settings.aiKeySet ? t('module.turnstile_saved') : ''} bind:value={settings.aiKey} />
		</label>
		<label class="setting"><span>{t('module.ai_model')}</span><input type="text" list="ai-models" autocomplete="off" bind:value={settings.aiModel} /></label>
		<label class="setting"><span>{t('module.ai_search')}</span>
			<input type="checkbox" role="switch" bind:checked={settings.aiSearch} onchange={() => (settings.aiEmbedModel ||= embedModels[settings.aiProvider])} />
		</label>
		{#if settings.aiSearch}
			<label class="setting"><span>{t('module.ai_embed_model')}</span>
				<input type="text" list="ai-models" autocomplete="off" placeholder={embedModels[settings.aiProvider]} bind:value={settings.aiEmbedModel} />
			</label>
			{#if queue.meaning}<div class="setting"><span>{t('processing.meaning')}</span><span class="muted">{queue.meaning}</span></div>{/if}
			{#if !settings.content || modules.content === 'missing'}<p class="muted">{t('module.ai_search_content')}</p>{/if}
		{/if}
		{#if external}<p class="muted">{t(settings.aiSearch ? 'module.ai_external_all' : 'module.ai_external')}</p>{/if}
		<datalist id="ai-models">{#each models as m (m)}<option value={m}></option>{/each}</datalist>
		<div class="setting"><span></span><button type="button" onclick={loadModels}><RefreshCw size={17} />{t('module.ai_models')}</button></div>
	</ModuleCard>
{:else if section === 'mail'}
	<ModuleCard title={t('module.mail')} bind:on={settings.mail} state={modules.mail}>
		<label class="setting"><span>{t('module.mail_host')}</span><input type="text" autocomplete="off" placeholder="smtp.example.com" bind:value={settings.mailHost} /></label>
		<label class="setting"><span>{t('module.mail_security')}</span>
			<select bind:value={settings.mailSecurity} onchange={(e) => (settings.mailPort = { starttls: 587, tls: 465, none: 25 }[e.currentTarget.value])}>
				<option value="starttls">STARTTLS</option>
				<option value="tls">TLS</option>
				<option value="none">{t('module.mail_plain')}</option>
			</select>
		</label>
		<label class="setting"><span>{t('module.mail_port')}</span><input type="number" min="1" max="65535" required bind:value={settings.mailPort} /></label>
		<label class="setting"><span>{t('module.mail_user')}</span><input type="text" autocomplete="off" bind:value={settings.mailUser} /></label>
		<label class="setting"><span>{t('module.mail_password')}</span>
			<input type="password" autocomplete="new-password" placeholder={settings.mailPasswordSet ? t('module.turnstile_saved') : ''} bind:value={settings.mailPassword} />
		</label>
		<label class="setting"><span>{t('module.mail_from')}</span><input type="text" autocomplete="off" placeholder="FlowCloud <cloud@example.com>" bind:value={settings.mailFrom} /></label>
		<label class="setting"><span>{t('module.site_url')}</span><input type="url" autocomplete="off" bind:value={settings.siteURL} /></label>
		<div class="setting"><span></span><button type="button" onclick={testMail}><Mail size={17} />{t('module.mail_test')}</button></div>
	</ModuleCard>
{:else if section === 'access'}
	<ModuleCard title={t('module.webdav')} bind:on={settings.webdav} state={modules.webdav}>
		<label class="setting"><span>{t('settings.webdav')}</span><input type="text" readonly value={`${location.origin}/dav/`} onfocus={(e) => e.currentTarget.select()} /></label>
	</ModuleCard>
	<ModuleCard title={t('module.turnstile')} bind:on={settings.turnstile} state={modules.turnstile}>
		<label class="setting"><span>{t('module.turnstile_site')}</span><input type="text" autocomplete="off" bind:value={settings.turnstileSite} /></label>
		<label class="setting"><span>{t('module.turnstile_secret')}</span>
			<input type="password" autocomplete="new-password" placeholder={settings.turnstileSecretSet ? t('module.turnstile_saved') : ''} bind:value={settings.turnstileSecret} />
		</label>
	</ModuleCard>
{:else if section === 'storage'}
	<section class="card">
		<label class="setting"><span>{t('processing.trash_days')}</span>
			<select bind:value={settings.trashDays}>
				{#each spans(settings.trashDays) as n (n)}<option value={n}>{n ? t('processing.days', { count: n }) : t('processing.never')}</option>{/each}
			</select>
		</label>
		<label class="setting"><span>{t('processing.version_days')}</span>
			<select bind:value={settings.versionDays}>
				{#each spans(settings.versionDays) as n (n)}<option value={n}>{n ? t('processing.days', { count: n }) : t('processing.no_versions')}</option>{/each}
			</select>
		</label>
		<div class="setting"><span>{t('admin.disk')}</span><button type="button" onclick={rescan}><RefreshCw size={17} />{t('admin.rescan')}</button></div>
	</section>
{:else if section === 'updates'}
	<section class="card">
		{#if version}
			<div class="setting">
				<span>{t('update.version')}</span>
				{#if version.current}<span class="badge on">{t('update.current')}</span>{/if}
				{#if version.revision}
					<a href="{version.repository}/commit/{version.revision}" target="_blank" rel="noreferrer">{version.revision.slice(0, 7)}{version.released ? ` · ${formatDate(version.released)}` : ''}</a>
				{:else}
					<span class="muted">{t('update.unknown')}</span>
				{/if}
			</div>
			<div class="setting"><span>{t('update.source')}</span><a href={version.repository} target="_blank" rel="noreferrer">{version.repository.replace('https://', '')}</a></div>
		{/if}
		<label class="setting"><span>{t('processing.update_check')}</span><input type="checkbox" role="switch" bind:checked={settings.updateCheck} /></label>
	</section>
	<UpdateNotice />
{/if}

<style>
	section {
		padding: 0.3rem 1rem;
	}
	.setting {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 0.4rem 1.5rem;
		padding: 0.6rem 0;
		border-top: 1px solid var(--line);
	}
	section .setting:first-child {
		border-top: 0;
	}
	.setting > span:first-child {
		flex: 1 1 11rem;
	}
	.setting > input:not([type='checkbox']),
	.setting > select {
		flex: 0 1 17rem;
		min-width: 0;
		background: var(--panel);
	}
	.many {
		display: flex;
		flex-wrap: wrap;
		gap: 0.4rem 1rem;
		flex: 0 1 17rem;
	}
	.many label {
		display: flex;
		align-items: center;
		gap: 0.4rem;
	}
	p {
		margin: 0;
		padding: 0.6rem 0;
		font-size: 0.9rem;
	}
	@media (max-width: 40rem) {
		.setting > input:not([type='checkbox']),
		.setting > select,
		.many {
			flex: 1 1 100%;
		}
	}
</style>
