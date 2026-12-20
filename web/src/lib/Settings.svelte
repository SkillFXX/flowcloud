<script>
	import { User, SlidersHorizontal, Lock, ShieldCheck, Pencil, Trash2 } from '@lucide/svelte';
	import { api, formatDate, formatSize } from './api.js';
	import { loadPeople } from './people.svelte.js';
	import { theme, chooseTheme } from './theme.svelte.js';
	import Avatar from './Avatar.svelte';
	import Admin from './Admin.svelte';

	let { user, tab, navigate, onchange } = $props();
	let profile = $state(null);
	let password = $state({ current: '', next: '', again: '' });
	let message = $state({ text: '', error: false });
	let language = $state('fr');
	let savedEmail = $state('');
	let confirmation = $state(''); // mot de passe, pour changer d'adresse
	let picker = $state();

	const tabs = $derived(
		[
			{ id: '', label: 'Profil', icon: User },
			{ id: 'preferences', label: 'Préférences', icon: SlidersHorizontal },
			{ id: 'security', label: 'Mot de passe et sécurité', icon: Lock },
			user.admin && { id: 'admin', label: 'Administration', icon: ShieldCheck }
		].filter(Boolean)
	);
	const current = $derived(tabs.some((t) => t.id === tab) ? tab : '');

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
		}, 'Profil enregistré.');
	}

	// La photo est recadrée au carré et réduite ici : on n'envoie que 512 pixels de côté.
	async function square(file) {
		const image = await createImageBitmap(file).catch(() => {
			throw new Error('Ce fichier n’est pas une image lisible.');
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
			if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error || 'Envoi impossible.');
			await refresh();
		}, 'Photo de profil enregistrée.');
	}

	const removePhoto = () =>
		run(async () => {
			await api('DELETE', '/account/avatar');
			await refresh();
		}, 'Photo de profil retirée.');

	function savePassword(event) {
		event.preventDefault();
		if (password.next !== password.again) return (message = { text: 'Les deux nouveaux mots de passe sont différents.', error: true });
		run(async () => {
			await api('PUT', '/account/password', { current: password.current, password: password.next });
			password = { current: '', next: '', again: '' };
		}, 'Mot de passe changé. Vos autres appareils ont été déconnectés.');
	}

	const themes = [
		['auto', 'Automatique'],
		['light', 'Clair'],
		['dark', 'Sombre']
	];
</script>

<h2>Paramètres</h2>
<nav aria-label="Sections des paramètres">
	{#each tabs as t (t.id)}
		<button class={{ active: current === t.id }} onclick={() => navigate({ view: 'settings', ...(t.id && { tab: t.id }) })}><t.icon size={18} />{t.label}</button>
	{/each}
</nav>
{#if message.text}<p class={{ error: message.error }} role="status">{message.text}</p>{/if}

{#if current === 'admin'}
	<Admin me={user.username} {onchange} />
{:else if current === 'preferences'}
	<div class="column">
		<fieldset>
			<legend>Thème</legend>
			<div class="choices">
				{#each themes as [value, label]}
					<label class={{ choice: true, on: theme.choice === value }}>
						<input type="radio" name="theme" {value} checked={theme.choice === value} onchange={() => run(() => chooseTheme(value, language), 'Thème enregistré.')} />
						{label}
					</label>
				{/each}
			</div>
			<p class="muted">« Automatique » suit le réglage de votre appareil.</p>
		</fieldset>
		<label class="field">Langue
			<select bind:value={language}>
				<option value="fr">Français</option>
			</select>
			<span class="muted">D’autres langues viendront plus tard.</span>
		</label>
	</div>
{:else if current === 'security'}
	<form class="column" onsubmit={savePassword}>
		<label class="field">Mot de passe actuel<input type="password" autocomplete="current-password" required bind:value={password.current} /></label>
		<label class="field">Nouveau mot de passe<input type="password" autocomplete="new-password" minlength="10" required bind:value={password.next} /><span class="muted">10 caractères minimum.</span></label>
		<label class="field">Nouveau mot de passe, une seconde fois<input type="password" autocomplete="new-password" required bind:value={password.again} /></label>
		<button class="primary">Changer le mot de passe</button>
	</form>
{:else if profile}
	<div class="profile">
		<form class="column" onsubmit={saveProfile}>
			<label class="field">Adresse e-mail
				<input type="email" maxlength="200" autocomplete="email" required={!!savedEmail} bind:value={profile.email} />
				<span class="muted">{savedEmail ? 'Elle sert à vous connecter.' : 'Ajoutez-la : elle servira à vous connecter à la place de votre ancien nom.'}</span>
			</label>
			{#if profile.email.trim() !== savedEmail}
				<label class="field">Mot de passe actuel<input type="password" autocomplete="current-password" required bind:value={confirmation} /></label>
			{/if}
			<label class="field">Nom d’affichage
				<input type="text" maxlength="80" autocomplete="name" placeholder={user.username} bind:value={profile.name} />
				<span class="muted">C’est le nom que les autres voient. Il peut s’agir de votre vrai nom ou d’un pseudonyme.</span>
			</label>
			<button class="primary">Enregistrer</button>
			<dl>
				<div><dt>Date d’inscription</dt><dd>{formatDate(new Date(profile.created).getTime())}</dd></div>
				<div><dt>Groupes</dt><dd>{profile.groups.join(', ') || 'Aucun'}</dd></div>
				<div><dt>Stockage utilisé</dt><dd>{formatSize(profile.used)}{profile.quota ? ` sur ${formatSize(profile.quota)}` : ' (sans limite)'}</dd></div>
			</dl>
		</form>
		<div class="photo">
			<strong>Photo de profil</strong>
			<Avatar username={user.username} size={15} />
			<input bind:this={picker} type="file" accept="image/*" hidden onchange={setPhoto} />
			<div>
				<button onclick={() => picker.click()}><Pencil size={17} />Modifier</button>
				{#if profile.avatar}<button class="icon" aria-label="Retirer la photo" title="Retirer la photo" onclick={removePhoto}><Trash2 size={18} /></button>{/if}
			</div>
		</div>
	</div>
{/if}

<style>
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
