<script>
	import '@fontsource-variable/roboto';
	import '@fontsource-variable/outfit';
	import '../app.css';
	import { i18n } from '#lib/i18n.svelte.js';
	let { children } = $props();
</script>

<!-- Changer de langue reconstruit l'interface : les textes fixés à l'ouverture d'un écran se mettent à jour. -->
{#key i18n.locale}
	{@render children()}
{/key}
