<script>
	import { t } from './i18n.svelte.js';
	// Barre de recherche d'une personne ou d'un groupe.
	import { Search } from '@lucide/svelte';
	import Avatar from './Avatar.svelte';

	// exclude : ceux qui ont déjà accès, sous la forme « u:nom » ou « g:nom »
	let { people, groups, exclude, onpick } = $props();
	let text = $state('');
	let open = $state(false);
	let index = $state(0);

	const plain = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
	const matches = $derived.by(() => {
		const wanted = plain(text.trim());
		return [
			// L'identifiant n'est montré que pour départager deux personnes du même nom.
			...people.map((p) => ({ key: `u:${p.username}`, username: p.username, name: p.name, detail: people.some((o) => o !== p && o.name === p.name) ? p.username : '' })),
			...groups.map((g) => ({ key: `g:${g}`, name: g, detail: t('share.group'), group: true }))
		].filter((m) => !exclude.includes(m.key) && (plain(m.name).includes(wanted) || plain(m.detail).includes(wanted))).slice(0, 8);
	});

	function pick(match) {
		if (!match) return;
		text = '';
		open = false;
		onpick(match.group ? { group: match.name } : { username: match.username });
	}

	function key(event) {
		if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
			event.preventDefault();
			open = true;
			index = (index + (event.key === 'ArrowDown' ? 1 : -1) + matches.length) % (matches.length || 1);
		} else if (event.key === 'Enter') {
			event.preventDefault();
			if (open) pick(matches[index]);
		} else if (event.key === 'Escape' && open) {
			event.preventDefault(); // ne ferme pas la fenêtre
			open = false;
		}
	}
</script>

<div class="picker">
	<div class="field">
		<Search size={18} />
		<input
			type="text"
			role="combobox"
			aria-expanded={open}
			aria-controls="people-results"
			aria-label={t('people.label')}
			placeholder={t('people.placeholder')}
			autocomplete="off"
			bind:value={text}
			onfocus={() => (open = true)}
			onclick={() => (open = true)}
			oninput={() => ((open = true), (index = 0))}
			onblur={() => (open = false)}
			onkeydown={key}
		/>
	</div>
	{#if open}
		<ul id="people-results" role="listbox">
			{#each matches as m, i (m.key)}
				<!-- preventDefault : le champ garde le focus pendant le clic -->
				<li role="option" aria-selected={i === index}>
					<button type="button" onmousedown={(e) => e.preventDefault()} onclick={() => pick(m)}>
						<Avatar username={m.username} group={m.group} size={1.9} />
						<span class="name">{m.name}</span>
						<span class="muted">{m.group ? m.detail : m.name === m.detail ? '' : m.detail}</span>
					</button>
				</li>
			{:else}
				<li class="muted none">{t('search.none_short')}</li>
			{/each}
		</ul>
	{/if}
</div>

<style>
	.field {
		display: flex;
		align-items: center;
		gap: 0.6rem;
		padding: 0 0.9rem;
		background: var(--card);
		border: 1px solid var(--line);
		border-radius: 10px;
		color: var(--muted);
	}
	.field:focus-within {
		border-color: var(--accent);
	}
	input {
		flex: 1;
		min-width: 0;
		height: 3rem;
		border: 0;
		outline: 0;
		background: none;
		color: var(--text);
	}
	ul {
		list-style: none;
		margin: 0.3rem 0 0;
		padding: 0.3rem;
		max-height: 14rem;
		overflow: auto;
		background: var(--card);
		border: 1px solid var(--line);
		border-radius: 10px;
	}
	button {
		width: 100%;
		justify-content: flex-start;
		border: 0;
		font-weight: 400;
	}
	li[aria-selected='true'] button {
		background: var(--hover);
	}
	.name {
		flex: 1;
		text-align: left;
	}
	.none {
		padding: 0.6rem;
	}
</style>
