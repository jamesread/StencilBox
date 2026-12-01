<template>
	<Section title = "System Details" :icon = "Settings01Icon">
		<dl>
			<dt>Build configs directory</dt>
			<dd>{{status?.buildConfigsDir}}
				<span v-if="status?.inContainer"> (container volume)</span>
				<span v-else> (on host)</span>
			</dd>

			<dt>Template directories</dt>
			<dd>{{status?.templatesPath}}</dd>

			<dt>Custom templates directory</dt>
			<dd>{{status?.customTemplatesPath}}</dd>

			<dt>Output path</dt>
			<dd>{{status?.outputPath}}</dd>

			<dt>
				<abbr title = "Where built pages are published (STENCILBOX_BUILD_URL_BASE).">External URL base</abbr>
			</dt>
			<dd>
				<a v-if="status?.buildUrlBase" :href="status.buildUrlBase" target="_blank">{{ status.buildUrlBase }}</a>
				<span v-else class = "subtle">Not set, built pages use this server's address ({{ origin }})</span>
				(<a href = "https://jamesread.github.io/StencilBox/config/build_urls.html">Docs</a>)
			</dd>

			<dt>
				<abbr title = "The web UI's external address (STENCILBOX_WEBUI_URL_BASE), used in links from built pages.">Web UI URL base</abbr>
			</dt>
			<dd>
				<span v-if="status?.webuiUrlBase">{{ status.webuiUrlBase }}</span>
				<span v-else class = "subtle">Not set, links use a relative path</span>
			</dd>

			<dt>In container</dt>
			<dd>{{status?.inContainer}}</dd>
		</dl>
	</Section>

	<Section
		v-if = "canViewHealth"
		title = "Health"
		subtitle = "Problems found by background checks, which run every 15 minutes."
		:icon = "HealthIcon"
		:padding = "false"
		>
		<template #toolbar>
			<button type = "button" class = "inline-icon neutral" :disabled = "running" @click = "runChecks">
				<HugeiconsIcon :icon = "RefreshIcon" width = "1em" height = "1em" :strokeWidth = "2.5" aria-hidden = "true" />
				<span>{{ running ? 'Running…' : 'Run checks' }}</span>
			</button>
		</template>

		<p v-if = "healthError" class = "inline-notification bad padding">{{ healthError }}</p>
		<p v-else-if = "healthLoaded && issues.length === 0" class = "padding">
			No issues found.
			<span v-if = "pendingChecks > 0" class = "subtle">{{ pendingChecks }} check(s) have not run yet.</span>
		</p>

		<Table v-if = "issues.length > 0" :headers = "issueHeaders" :data = "issues">
			<template #cell-severity = "{ row }">
				<span class = "tag" :class = "severityClass(row.severity)">{{ row.severity }}</span>
			</template>

			<template #cell-title = "{ row }">
				<router-link v-if = "row.link" :to = "row.link">{{ row.title }}</router-link>
				<span v-else>{{ row.title }}</span>
				<p class = "subtle">{{ row.detail }}</p>
			</template>

			<template #cell-lastSeen = "{ row }">
				<span :title = "formatTime(row.firstSeenUnix) + ' first seen'">{{ formatTime(row.lastSeenUnix) }}</span>
				<span v-if = "row.occurrences > 1" class = "subtle"> ({{ row.occurrences }}×)</span>
			</template>

			<template #cell-actions = "{ row }">
				<button type = "button" class = "neutral" :disabled = "acknowledging === row.id" @click = "acknowledge(row)">
					Acknowledge
				</button>
			</template>
		</Table>
	</Section>
</template>

<script setup>
	import { ref, computed, onMounted } from 'vue';
	import { HugeiconsIcon } from '@hugeicons/vue';
	import Section from 'picocrank/vue/components/Section.vue';
	import Table from 'picocrank/vue/components/Table.vue';
	import { HealthIcon, RefreshIcon, Settings01Icon } from '@hugeicons/core-free-icons';
	import { fetchAppStatus, useAppStatus, errorMessage } from '../../scripts/appStatus.js';

	const status = ref(null)
	const origin = window.location.origin

	const { hasPermission } = useAppStatus()
	const canViewHealth = computed(() => hasPermission('system.health'))

	const issueHeaders = [
		{ label: 'Severity', key: 'severity', width: '10%', sortable: true },
		{ label: 'Issue', key: 'title', width: '50%' },
		{ label: 'Check', key: 'checkTitle', width: '15%', sortable: true },
		{ label: 'Last seen', key: 'lastSeen', width: '15%' },
		{ label: '', key: 'actions', width: '10%' },
	]

	const issues = ref([])
	const checks = ref([])
	const healthLoaded = ref(false)
	const healthError = ref('')
	const running = ref(false)
	const acknowledging = ref(null)

	const pendingChecks = computed(() => checks.value.filter((c) => c.status === 'pending').length)

	const severityOrder = { error: 0, warning: 1, info: 2 }

	function severityClass(severity) {
		return { error: 'bad', warning: 'warning', info: 'info' }[severity] || ''
	}

	function formatTime(unix) {
		if (!unix) {
			return ''
		}
		return new Date(Number(unix) * 1000).toLocaleString()
	}

	async function getStatus() {
		status.value = await window.client.getStatus();
	}

	async function loadHealth() {
		healthError.value = ''
		try {
			const res = await window.client.listHealthIssues({})
			issues.value = [...res.issues].sort((a, b) =>
				(severityOrder[a.severity] ?? 9) - (severityOrder[b.severity] ?? 9) || a.title.localeCompare(b.title))
			checks.value = res.checks
		} catch (e) {
			healthError.value = errorMessage(e, 'Could not load health issues')
		} finally {
			healthLoaded.value = true
		}
	}

	async function runChecks() {
		running.value = true
		try {
			await window.client.runHealthChecks({})
			await Promise.all([loadHealth(), fetchAppStatus({ force: true })])
		} catch (e) {
			healthError.value = errorMessage(e, 'Could not run health checks')
		} finally {
			running.value = false
		}
	}

	async function acknowledge(issue) {
		acknowledging.value = issue.id
		try {
			await window.client.acknowledgeHealthIssue({ id: issue.id, acknowledged: true })
			await Promise.all([loadHealth(), fetchAppStatus({ force: true })])
		} catch (e) {
			healthError.value = errorMessage(e, 'Could not acknowledge the issue')
		} finally {
			acknowledging.value = null
		}
	}

	onMounted(async () => {
		getStatus();
		await fetchAppStatus()
		if (canViewHealth.value) {
			loadHealth()
		}
	});
</script>
