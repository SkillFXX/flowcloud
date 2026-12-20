<script>
	// Prévient l'administrateur qu'une version plus récente est publiée.
	import { onMount } from 'svelte';
	import { CircleArrowUp } from '@lucide/svelte';
	import { api } from './api.js';
	import Modal from './Modal.svelte';

	let update = $state(null);
	let open = $state(false);

	onMount(() => {
		const check = () => api('GET', '/update').then((u) => (update = u), () => {});
		check();
		const timer = setInterval(check, 60 * 60 * 1000);
		return () => clearInterval(timer);
	});
</script>

{#if update?.available}
	<div class="card">
		<strong><CircleArrowUp size={17} />Mise à jour disponible</strong>
		<span class="muted">{update.count} changement{update.count > 1 ? 's' : ''} depuis votre version</span>
		<button class="primary" onclick={() => (open = true)}>Mettre à jour</button>
	</div>
{/if}

{#if open}
	<Modal title="Mettre à jour FlowCloud" onclose={() => (open = false)}>
		<p>Sur le serveur, dans le dossier de FlowCloud :</p>
		<pre>./update.sh</pre>
		<p class="muted">Le script sauvegarde la base, récupère la nouvelle version et relance FlowCloud. Installé sans Docker : <code>git pull</code>, puis reconstruire.</p>
		<p><a href={update.url} target="_blank" rel="noreferrer">Voir ce qui change</a></p>
	</Modal>
{/if}

<style>
	.card {
		display: flex;
		flex-direction: column;
		gap: 0.45rem;
		padding: 0.8rem;
		margin-top: 0.6rem;
		border-color: var(--accent);
	}
	strong {
		display: flex;
		align-items: center;
		gap: 0.45rem;
	}
	span {
		font-size: 0.85rem;
	}
	pre {
		padding: 0.6rem 0.8rem;
		border-radius: 8px;
		background: var(--bg);
		user-select: all;
	}
</style>
