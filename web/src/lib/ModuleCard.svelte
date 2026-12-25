<script>
	// Un module : son interrupteur, son état, et ses réglages quand il est activé.
	import ModuleState from './ModuleState.svelte';
	let { title, on = $bindable(), state, installed = false, children } = $props();
</script>

<section class="card">
	<label>
		<strong>{title}</strong>
		<ModuleState {on} {state} {installed} />
		<input type="checkbox" role="switch" bind:checked={on} />
	</label>
	{#if on && children}<div>{@render children()}</div>{/if}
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
	strong {
		flex: 1;
		font-weight: 500;
	}
</style>
