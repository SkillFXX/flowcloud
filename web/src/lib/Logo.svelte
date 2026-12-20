<script>
	let { size = 36, name = true } = $props();
</script>

<span class="logo">
	<img src="/favicon.svg" alt="" width={size} height={size} />
	{#if name}<span>Flow<b>Cloud</b></span>{/if}
</span>

<style>
	.logo {
		display: inline-flex;
		align-items: center;
		gap: 0.6rem;
		font-family: 'Outfit Variable', sans-serif;
		font-size: 1.45rem;
		font-weight: 400;
		white-space: nowrap;
	}
	b {
		font-weight: 700;
	}
</style>
