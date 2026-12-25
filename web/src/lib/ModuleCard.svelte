<script>
	import { t } from './i18n.svelte.js';
	// Un module : son interrupteur, son état, et ses réglages quand il est activé.
	// running : nom du service installé pour lui, s'il y en a un ; désactiver le module ne l'arrête pas.
	import ModuleState from './ModuleState.svelte';
	let { title, on = $bindable(), state, running = '', children } = $props();
	const missing = $derived(state === 'missing');
</script>

<section class="card">
	<label>
		<strong>{title}</strong>
		<ModuleState {on} {state} />
		{#if !missing}<input type="checkbox" role="switch" bind:checked={on} />{/if}
	</label>
	{#if missing}
		<p class="muted">{t('module.install')} <code>./install.sh</code></p>
	{:else if !on && running}
		<p class="muted">{t('module.still_running', { name: running })} <code>./install.sh</code></p>
	{:else if on && children}
		<div>{@render children()}</div>
	{/if}
</section>

<style>
	section {
		padding: 0 1rem;
		margin-bottom: 0.8rem;
	}
	label {
		display: flex;
		align-items: center;
		gap: 0.8rem;
		padding: 0.9rem 0;
		cursor: pointer;
	}
	p {
		margin: 0;
		padding-bottom: 0.9rem;
		font-size: 0.9rem;
	}
	code {
		user-select: all;
	}
	strong {
		flex: 1;
		font-weight: 500;
	}
</style>
