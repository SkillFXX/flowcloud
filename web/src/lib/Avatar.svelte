<script>
	// Photo de profil, à défaut l'initiale du nom.
	import { Users } from '@lucide/svelte';
	import { avatarUrl, display } from './people.svelte.js';

	let { username = '', group = false, size = 2.4 } = $props();
	const url = $derived(group ? '' : avatarUrl(username));
</script>

<span class="avatar" style:--size="{size}rem" aria-hidden="true">
	{#if group}<Users size={size * 7} />{:else if url}<img src={url} alt="" />{:else}{display(username)[0]?.toUpperCase()}{/if}
</span>

<style>
	.avatar {
		display: grid;
		place-items: center;
		flex: none;
		width: var(--size);
		height: var(--size);
		overflow: hidden;
		border-radius: 999px;
		background: var(--accent-soft);
		color: var(--accent);
		font-weight: 600;
		font-size: calc(var(--size) * 0.42);
	}
	img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
</style>
