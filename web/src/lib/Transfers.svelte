<script>
	import { t } from './i18n.svelte.js';
	import { X } from '@lucide/svelte';
	import { transfers } from './transfers.svelte.js';

	const list = $derived(transfers.list);
	const duplicates = $derived(list.filter((t) => t.duplicate).length);
	const finished = $derived(list.every((t) => t.done || t.error));
</script>

<svelte:window onbeforeunload={(e) => !finished && e.preventDefault()} />

{#if list.length}
	<aside class="card" aria-label={t('transfers.uploads')}>
		<header>
			<strong>{list.every((t) => t.task) ? t('transfers.operations') : list.some((t) => t.task) ? t('transfers.transfers') : t('transfers.uploads')} {list.filter((t) => t.done).length}/{list.length}</strong>
			{#if duplicates}<span class="muted">{t('transfers.duplicates', { count: duplicates })}</span>{/if}
			{#if finished}<button class="icon" aria-label={t('common.close')} onclick={() => (transfers.list = [])}><X size={18} /></button>{/if}
		</header>
		{#each list as item}
			<div>
				<span class="ellipsis">{item.name}</span>
				{#if item.error}<span class="error">{item.error}</span>
				{:else if item.duplicate}<span class="muted">{t('transfers.already_there')}</span>
				{:else}<progress max={item.size || 1} value={item.task ? (item.done ? 1 : undefined) : item.done ? item.size || 1 : item.sent}></progress>{/if}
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
