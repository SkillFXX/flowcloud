<script>
	import { t } from './i18n.svelte.js';
	import { X } from '@lucide/svelte';
	let { title, onclose, children } = $props();
	const open = (node) => node.showModal();
</script>

<dialog {@attach open} onclose={onclose}>
	<header>
		<h2>{title}</h2>
		<button class="icon" aria-label={t('common.close')} onclick={onclose}><X size={20} /></button>
	</header>
	{@render children()}
</dialog>

<style>
	dialog {
		background: var(--panel);
		color: var(--text);
		border: 1px solid var(--line);
		border-radius: 16px;
		width: min(30rem, calc(100vw - 2rem));
		padding: 1.2rem;
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.45);
	}
	header {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 1rem;
		margin-bottom: 1rem;
	}
	h2 {
		margin: 0;
		font-size: 1.1rem;
		overflow-wrap: anywhere;
	}
</style>
