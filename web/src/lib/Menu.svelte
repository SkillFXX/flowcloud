<script>
	// Menu flottant ouvert à la position (x, y) : clic droit, « ⋯ », « Nouveau »…
	let { x, y, items, onclose } = $props();
	let width = $state(0);
	let height = $state(0);
	let viewport = $state({ w: 0, h: 0 });
	const left = $derived(Math.max(8, Math.min(x, viewport.w - width - 8)));
	const top = $derived(Math.max(8, Math.min(y, viewport.h - height - 8)));
</script>

<svelte:window bind:innerWidth={viewport.w} bind:innerHeight={viewport.h} onkeydown={(e) => e.key === 'Escape' && onclose()} onresize={onclose} />

<div class="veil" role="presentation" onclick={onclose} oncontextmenu={(e) => (e.preventDefault(), onclose())}></div>
<div class="menu" role="menu" style:left="{left}px" style:top="{top}px" bind:offsetWidth={width} bind:offsetHeight={height}>
	{#each items.filter(Boolean) as item}
		{#if item.separator}
			<hr />
		{:else if item.href}
			<a role="menuitem" href={item.href} onclick={onclose}>
				{#if item.icon}<item.icon size={18} />{/if}{item.label}
			</a>
		{:else}
			<button role="menuitem" class={{ danger: item.danger, active: item.active }} onclick={() => (onclose(), item.run())}>
				{#if item.icon}<item.icon size={18} />{/if}{item.label}
			</button>
		{/if}
	{/each}
</div>

<style>
	.veil {
		position: fixed;
		inset: 0;
		z-index: 40;
	}
	.menu {
		position: fixed;
		z-index: 41;
		min-width: 13rem;
		display: flex;
		flex-direction: column;
		padding: 0.35rem;
		background: var(--card);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		box-shadow: 0 10px 34px rgb(0 0 0 / 0.35);
	}
	button,
	a {
		display: flex;
		align-items: center;
		justify-content: flex-start;
		gap: 0.7rem;
		border: 0;
		border-radius: 8px;
		padding: 0.55rem 0.7rem;
		min-height: 0;
		font-weight: 400;
		color: var(--text);
		text-decoration: none;
		background: none;
		text-align: left;
	}
	button:hover,
	a:hover {
		background: var(--hover);
	}
	hr {
		width: 100%;
		height: 0;
		margin: 0.3rem 0;
		border: 0;
		border-top: 1px solid var(--line);
	}
	button.danger {
		color: var(--danger);
	}
	button.active {
		color: var(--accent);
	}
</style>
