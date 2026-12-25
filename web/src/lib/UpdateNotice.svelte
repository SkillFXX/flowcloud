<script>
	import { t } from './i18n.svelte.js';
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
		<strong><CircleArrowUp size={17} />{t('update.available')}</strong>
		<span class="muted">{t('update.count', { count: update.count })}</span>
		<button class="primary" onclick={() => (open = true)}>{t('update.action')}</button>
	</div>
{/if}

{#if open}
	<Modal title={t('update.title')} onclose={() => (open = false)}>
		<p>{t('update.on_server')}</p>
		<pre>./install.sh update</pre>
		<p class="muted">{@html t('update.script_help')}</p>
		<p><a href={update.url} target="_blank" rel="noreferrer">{t('update.changes')}</a></p>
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
