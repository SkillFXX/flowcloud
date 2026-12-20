<script>
	import { X } from '@lucide/svelte';
	import { transfers } from './transfers.svelte.js';

	const list = $derived(transfers.list);
	const duplicates = $derived(list.filter((t) => t.duplicate).length);
	const finished = $derived(list.every((t) => t.done || t.error));
</script>

<svelte:window onbeforeunload={(e) => !finished && e.preventDefault()} />

{#if list.length}
	<aside class="card" aria-label="Envois">
		<header>
			<strong>{list.every((t) => t.task) ? 'Opérations' : list.some((t) => t.task) ? 'Transferts' : 'Envois'} {list.filter((t) => t.done).length}/{list.length}</strong>
			{#if duplicates}<span class="muted">{duplicates} déjà présente{duplicates > 1 ? 's' : ''}</span>{/if}
			{#if finished}<button class="icon" aria-label="Fermer" onclick={() => (transfers.list = [])}><X size={18} /></button>{/if}
		</header>
		{#each list as t}
			<div>
				<span class="ellipsis">{t.name}</span>
				{#if t.error}<span class="error">{t.error}</span>
				{:else if t.duplicate}<span class="muted">Déjà présente</span>
				{:else}<progress max={t.size || 1} value={t.task ? (t.done ? 1 : undefined) : t.done ? t.size || 1 : t.sent}></progress>{/if}
			</div>
		{/each}
	</aside>
{/if}

<style>
	aside {
		position: fixed;
		right: 1rem;
		bottom: 1rem;
		z-index: 30;
		width: min(22rem, calc(100vw - 2rem));
		max-height: 40dvh;
		overflow: auto;
		padding: 0.8rem;
		box-shadow: 0 8px 30px rgb(0 0 0 / 0.3);
	}
	header,
	div {
		display: flex;
		justify-content: space-between;
		align-items: center;
		gap: 0.8rem;
		padding: 0.2rem 0;
	}
	.ellipsis {
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	progress {
		width: 7rem;
		flex: none;
	}
</style>
