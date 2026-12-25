<script>
	import { t, i18n } from './i18n.svelte.js';
	import { X, ChevronDown, ChevronUp } from '@lucide/svelte';
	import { transfers, timeLeft } from './transfers.svelte.js';

	const list = $derived(transfers.list);
	const finished = $derived(list.every((t) => t.done || t.error));
	const failed = $derived(list.filter((t) => t.error).length);
	const files = $derived(list.filter((t) => !t.task && !t.error));
	const size = $derived(files.reduce((n, t) => n + t.size, 0));
	const sent = $derived(files.reduce((n, t) => n + (t.done ? t.size : t.sent), 0));
	const close = () => (transfers.list = []);

	let left = $state(null);
	$effect(() => {
		if (finished) return;
		const points = [];
		const timer = setInterval(() => (left = timeLeft(points)), 1000);
		return () => {
			clearInterval(timer);
			left = null;
		};
	});

	// Terminé sans échec : la file se ferme seule, sauf si la souris est dessus.
	let hover = $state(false);
	$effect(() => {
		if (!list.length || !finished || failed || hover) return;
		const timer = setTimeout(close, 3000);
		return () => clearTimeout(timer);
	});

	const unit = (n, name) => n.toLocaleString(i18n.locale, { style: 'unit', unit: name, unitDisplay: 'short' });
	function duration(s) {
		if (s < 55) return unit(Math.max(5, Math.ceil(s / 5) * 5), 'second');
		const minutes = Math.ceil(s / 60);
		if (minutes < 60) return unit(minutes, 'minute');
		return `${unit(Math.floor(minutes / 60), 'hour')} ${minutes % 60 ? unit(minutes % 60, 'minute') : ''}`.trim();
	}
</script>

<svelte:window onbeforeunload={(e) => !finished && e.preventDefault()} />

{#if list.length}
	<aside class={["card", transfers.small && "small"]} aria-label={t('transfers.uploads')} onpointerenter={(e) => (hover = e.pointerType === 'mouse')} onpointerleave={() => (hover = false)}>
		<header>
			<strong>{list.every((t) => t.task) ? t('transfers.operations') : list.some((t) => t.task) ? t('transfers.transfers') : t('transfers.uploads')} {list.filter((t) => t.done).length}/{list.length}</strong>
			{#if failed}<span class="error">{t('transfers.failed', { count: failed })}</span>
			{:else if left}<span class="muted">{t('transfers.left', { time: duration(left) })}</span>{/if}
			<button class="icon" aria-expanded={!transfers.small} aria-label={transfers.small ? t('transfers.expand') : t('transfers.collapse')} title={transfers.small ? t('transfers.expand') : t('transfers.collapse')} onclick={() => (transfers.small = !transfers.small)}>
				{#if transfers.small}<ChevronUp size={18} />{:else}<ChevronDown size={18} />{/if}
			</button>
			{#if finished}<button class="icon" aria-label={t('common.close')} title={t('common.close')} onclick={close}><X size={18} /></button>{/if}
		</header>
		{#if transfers.small}
			{#if !finished}<progress class="all" max={size || 1} value={size ? sent : undefined}></progress>{/if}
		{:else}
			<div class="list">
				{#each list as item}
					<div class="item">
						<span class="ellipsis">{item.name}</span>
						{#if item.error}<span class="error">{item.error}</span>
						{:else}<progress max={item.size || 1} value={item.task ? (item.done ? 1 : undefined) : item.done ? item.size || 1 : item.sent}></progress>{/if}
					</div>
				{/each}
			</div>
		{/if}
	</aside>
{/if}

<style>
	aside {
		position: fixed;
		right: 1rem;
		bottom: 1rem;
		z-index: 30;
		width: min(22rem, calc(100vw - 2rem));
		padding: 0.5rem 0.8rem;
		box-shadow: 0 8px 30px rgb(0 0 0 / 0.3);
	}
	.list {
		max-height: 40dvh;
		overflow: auto;
	}
	strong {
		margin-right: auto;
	}
	header .muted,
	header .error {
		font-size: 0.85rem;
	}
	header .icon + .icon {
		margin-left: -0.6rem;
	}
	header,
	.item {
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
	.all {
		display: block;
		width: 100%;
		margin: 0.2rem 0 0.3rem;
	}
	/* Écran étroit : réduite, la file laisse le bouton « Nouveau » accessible. */
	@media (max-width: 55rem) {
		.small {
			right: 6rem;
			width: min(22rem, calc(100vw - 7rem));
		}
	}
</style>
