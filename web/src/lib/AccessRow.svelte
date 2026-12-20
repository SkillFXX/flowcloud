<script>
	// Une personne ou un groupe qui a accès, avec son droit.
	import { Users, X } from '@lucide/svelte';

	let { name, group = false, canWrite, note = '', problem = '', manage = true, onright, onremove } = $props();
</script>

<li>
	<span class="avatar">{#if group}<Users size={17} />{:else}{name[0].toUpperCase()}{/if}</span>
	<span class="who">
		<span>{name}</span>
		{#if group || note}<span class="muted small">{[group ? 'Groupe' : '', note].filter(Boolean).join(' · ')}</span>{/if}
		{#if problem}<span class="error small">{problem}</span>{/if}
	</span>
	{#if manage}
		<select aria-label="Droit de {name}" value={canWrite ? 'w' : 'r'} onchange={(e) => onright(e.currentTarget.value === 'w')}>
			<option value="r">Lire</option>
			<option value="w">Modifier</option>
		</select>
		<button type="button" class="icon" aria-label="Retirer {name}" title="Retirer l'accès" onclick={onremove}><X size={19} /></button>
	{:else}
		<span class="muted">{canWrite ? 'Modifier' : 'Lire'}</span>
	{/if}
</li>

<style>
	li {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 0.45rem 0;
	}
	.avatar {
		display: grid;
		place-items: center;
		flex: none;
		width: 2.4rem;
		height: 2.4rem;
		border-radius: 999px;
		background: var(--accent-soft);
		color: var(--accent);
		font-weight: 600;
	}
	.who {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		overflow-wrap: anywhere;
	}
	.small {
		font-size: 0.85rem;
	}
</style>
