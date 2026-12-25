<script>
	import { User, SlidersHorizontal, Lock, ShieldCheck, Pencil, Trash2 } from '@lucide/svelte';
	import { api, features, formatDate, formatSize } from './api.js';
	import { loadPeople } from './people.svelte.js';
	import { theme, chooseTheme } from './theme.svelte.js';
	import { t, i18n, languages, setLocale } from './i18n.svelte.js';
	import Avatar from './Avatar.svelte';
	import Admin from './Admin.svelte';

	let { user, tab, navigate, onchange } = $props();
	let profile = $state(null);
	let password = $state({ current: '', next: '', again: '' });
	let message = $state({ text: '', error: false });
	let language = $derived(i18n.locale);
	let savedEmail = $state('');
	let confirmation = $state(''); // mot de passe, pour changer d'adresse
	let picker = $state();

	const tabs = $derived(
		[
			{ id: '', label: t('settings.profile'), icon: User },
			{ id: 'preferences', label: t('settings.preferences'), icon: SlidersHorizontal },
			{ id: 'security', label: t('settings.security'), icon: Lock },
			user.admin && { id: 'admin', label: t('settings.admin'), icon: ShieldCheck }
		].filter(Boolean)
	);
	const current = $derived(tabs.some((x) => x.id === tab) ? tab : '');

	const load = async () => {
		profile = await api('GET', '/account');
		savedEmail = profile.email;
	};
	load().catch((e) => (message = { text: e.message, error: true }));

	// Le message d'un onglet ne suit pas sur le suivant.
	$effect(() => {
		current;
		message = { text: '', error: false };
	});

	async function run(action, done) {
		try {
			await action();
			message = { text: done, error: false };
		} catch (e) {
			message = { text: e.message, error: true };
		}
	}

	async function refresh() {
		await Promise.all([load(), loadPeople(), onchange()]);
	}

	function saveProfile(event) {
		event.preventDefault();
		run(async () => {
			await api('PUT', '/account', { name: profile.name, email: profile.email.trim(), password: confirmation });
			confirmation = '';
			await refresh();
		}, t('settings.profile_saved'));
	}

	// La photo est recadrée au carré et réduite ici : on n'envoie que 512 pixels de côté.
	async function square(file) {
		const image = await createImageBitmap(file).catch(() => {
			throw new Error(t('settings.bad_image'));
		});
		const side = Math.min(image.width, image.height);
		const canvas = document.createElement('canvas');
		canvas.width = canvas.height = Math.min(512, side);
		const context = canvas.getContext('2d');
		context.fillStyle = '#fff';
		context.fillRect(0, 0, canvas.width, canvas.height);
		context.drawImage(image, (image.width - side) / 2, (image.height - side) / 2, side, side, 0, 0, canvas.width, canvas.height);
		return new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', 0.9));
	}

	function setPhoto(event) {
		const file = event.currentTarget.files[0];
		event.currentTarget.value = '';
		if (!file) return;
		run(async () => {
			const res = await fetch('/api/account/avatar', { method: 'PUT', headers: { 'X-FlowCloud': '1', 'Content-Type': 'image/jpeg' }, body: await square(file) });
			if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || t('settings.upload_failed'));
			await refresh();
		}, t('settings.photo_saved'));
	}

	const removePhoto = () =>
		run(async () => {
			await api('DELETE', '/account/avatar');
			await refresh();
		}, t('settings.photo_removed'));

	function savePassword(event) {
		event.preventDefault();
		if (password.next !== password.again) return (message = { text: t('settings.new_passwords_differ'), error: true });
		run(async () => {
			await api('PUT', '/account/password', { current: password.current, password: password.next });
			password = { current: '', next: '', again: '' };
		}, t('settings.password_changed'));
	}

	// La langue du compte suit la personne d'un appareil à l'autre, comme le thème.
	async function chooseLanguage(code) {
		await chooseTheme(theme.choice, code);
		setLocale(code);
	}

	let mail = $state(null);
	$effect(() => {
		if (current === 'preferences' && features.mail && !mail) api('GET', '/account/mail').then((m) => (mail = m), () => {});
	});
	const saveMail = () => run(() => api('PUT', '/account/mail', mail), t('settings.mail_saved'));

	const themes = [
		['auto', t('settings.theme_auto')],
		['light', t('settings.theme_light')],
		['dark', t('settings.theme_dark')]
	];
</script>

<h2>{t('common.settings')}</h2>
<nav aria-label={t('settings.sections')}>
	{#each tabs as tab_ (tab_.id)}
		<button class={{ active: current === tab_.id }} onclick={() => navigate({ view: 'settings', ...(tab_.id && { tab: tab_.id }) })}><tab_.icon size={18} />{tab_.label}</button>
	{/each}
</nav>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

{#if current === 'admin'}
	<Admin me={user.username} {onchange} />
{:else if current === 'preferences'}
	<div class="column">
		<fieldset>
			<legend>{t('settings.theme')}</legend>
			<div class="choices">
				{#each themes as [value, label]}
					<label class={{ choice: true, on: theme.choice === value }}>
						<input type="radio" name="theme" {value} checked={theme.choice === value} onchange={() => run(() => chooseTheme(value, language), t('settings.theme_saved'))} />
						{label}
					</label>
				{/each}
			</div>
		</fieldset>
		<label class="field">{t('settings.language')}
			<select value={i18n.locale} onchange={(e) => run(() => chooseLanguage(e.currentTarget.value), t('settings.language_saved'))}>
				{#each languages as lang (lang.code)}<option value={lang.code}>{lang.name}</option>{/each}
			</select>
		</label>
		{#if features.mail && mail}
			<fieldset>
				<legend>{t('settings.mail')}</legend>
				<label class="check"><input type="checkbox" bind:checked={mail.shares} onchange={saveMail} /> {t('settings.mail_shares')}</label>
				<label class="check"><input type="checkbox" bind:checked={mail.changes} onchange={saveMail} /> {t('settings.mail_changes')}</label>
			</fieldset>
		{/if}
		{#if features.webdav}
			<label class="field">{t('settings.webdav')}
				<input type="text" readonly value={`${location.origin}/dav/`} onfocus={(e) => e.currentTarget.select()} />
			</label>
		{/if}
	</div>
{:else if current === 'security'}
	<form class="column" onsubmit={savePassword}>
		<label class="field">{t('settings.current_password')}<input type="password" autocomplete="current-password" required bind:value={password.current} /></label>
		<label class="field">{t('settings.new_password')}<input type="password" autocomplete="new-password" minlength="10" required bind:value={password.next} /><span class="muted">{t('common.password_min')}</span></label>
		<label class="field">{t('settings.new_password_again')}<input type="password" autocomplete="new-password" required bind:value={password.again} /></label>
		<button class="primary">{t('settings.change_password')}</button>
	</form>
{:else if profile}
	<div class="profile">
		<form class="column" onsubmit={saveProfile}>
			<label class="field">{t('common.email')}
				<input type="email" maxlength="200" autocomplete="email" required={!!savedEmail} bind:value={profile.email} />
			</label>
			{#if profile.email.trim() !== savedEmail}
				<label class="field">{t('settings.current_password')}<input type="password" autocomplete="current-password" required bind:value={confirmation} /></label>
			{/if}
			<label class="field">{t('settings.display_name')}
				<input type="text" maxlength="80" autocomplete="name" placeholder={user.username} bind:value={profile.name} />
			</label>
			<button class="primary">{t('editor.save')}</button>
			<dl>
				<div><dt>{t('settings.joined')}</dt><dd>{formatDate(new Date(profile.created).getTime())}</dd></div>
				<div><dt>{t('settings.groups')}</dt><dd>{profile.groups.join(', ') || t('common.none')}</dd></div>
				<div><dt>{t('settings.storage_used')}</dt><dd>{formatSize(profile.used)}{profile.quota ? t('settings.of_quota', { quota: formatSize(profile.quota) }) : t('settings.unlimited')}</dd></div>
			</dl>
		</form>
		<div class="photo">
			<strong>{t('settings.photo')}</strong>
			<Avatar username={user.username} size={15} />
			<input bind:this={picker} type="file" accept="image/*" hidden onchange={setPhoto} />
			<div>
				<button onclick={() => picker.click()}><Pencil size={17} />{t('common.edit')}</button>
				{#if profile.avatar}<button class="icon" aria-label={t('settings.remove_photo')} title={t('settings.remove_photo')} onclick={removePhoto}><Trash2 size={18} /></button>{/if}
			</div>
		</div>
	</div>
{/if}

<style>
	.check {
		display: block;
		margin-top: 0.4rem;
	}
	nav {
		display: flex;
		gap: 0.4rem;
		overflow-x: auto;
		border-bottom: 1px solid var(--line);
		margin-bottom: 1.2rem;
	}
	nav button {
		flex: none;
		border: 0;
		border-bottom: 2px solid transparent;
		border-radius: 0;
		color: var(--muted);
	}
	nav button.active {
		color: var(--accent);
		border-bottom-color: var(--accent);
	}
	.profile {
		display: flex;
		flex-wrap: wrap-reverse;
		justify-content: flex-start;
		align-items: flex-start;
		gap: 2.5rem;
	}
	.column {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 1.3rem;
		width: min(44rem, 100%);
	}
	.profile .column {
		flex: 1 1 20rem;
		max-width: 44rem;
	}
	.photo {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0.6rem;
	}
	.photo :global(.avatar) {
		border-radius: 14px;
	}
	.field {
		display: flex;
		flex-direction: column;
		gap: 0.4rem;
		align-self: stretch;
		font-weight: 600;
	}
	.field span {
		font-weight: 400;
		font-size: 0.9rem;
	}
	.field input,
	.field select {
		min-height: 3rem;
		background: none;
		border: 1px solid var(--line);
		border-radius: 12px;
		padding: 0.5rem 1rem;
		font-weight: 400;
	}
	fieldset {
		border: 0;
		margin: 0;
		padding: 0;
	}
	legend {
		font-weight: 600;
		margin-bottom: 0.4rem;
	}
	.choices {
		display: flex;
		flex-wrap: wrap;
		gap: 0.6rem;
	}
	.choice {
		display: flex;
		align-items: center;
		gap: 0.5rem;
		padding: 0.7rem 1rem;
		border: 1px solid var(--line);
		border-radius: 12px;
		cursor: pointer;
	}
	.choice.on {
		border-color: var(--accent);
		background: var(--accent-soft);
	}
	dl {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
		gap: 1.2rem;
		align-self: stretch;
		margin: 0;
	}
	dt {
		font-weight: 600;
	}
	dd {
		margin: 0.2rem 0 0;
		color: var(--muted);
	}
</style>
