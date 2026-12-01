<template>
	<Section title="Build History" :icon="HistoryIcon" subtitle="Recent rebuilds of this build configuration" :padding="false">
		<p v-if="history.length === 0" class="subtle padding">No build history available yet.</p>

		<Table v-else :headers="headers" :data="history">
			<template #cell-timestamp="{ row }">
				{{ formatTimestamp(row.timestamp) }}
			</template>

			<template #cell-status="{ row }">
				<span class="tag" :class="row.isError ? 'bad' : 'good'" :title="row.status">
					{{ row.isError ? 'Error' : 'OK' }}
				</span>
			</template>

			<template #cell-builtBy="{ row }">
				<span v-if="row.builtBy" :title="row.builtBy">{{ row.builtByDisplayName || row.builtBy }}</span>
				<span v-else-if="row.isAutoRebuild" class="subtle">Automatic</span>
				<span v-else class="subtle">—</span>
			</template>

			<template #cell-type="{ row }">
				<span v-if="row.isAutoRebuild" class="tag">Auto-rebuild</span>
				<span v-else class="tag">Manual</span>
			</template>

			<template #cell-durationMs="{ row }">
				<span :class="row.durationMs === undefined || row.durationMs === null ? 'subtle' : ''">
					{{ formatBuildDuration(row.durationMs) }}
				</span>
			</template>

			<template #cell-outputSize="{ row }">
				<span v-if="row.outputSizeHumanReadable">{{ row.outputSizeHumanReadable }}</span>
				<span v-else class="subtle">N/A</span>
			</template>

			<template #cell-buildUrl="{ row }">
				<span v-if="row.buildUrl && !row.isError">
					<a :href="row.buildUrl" target="_blank">View</a>
				</span>
				<span v-else class="subtle">N/A</span>
			</template>
		</Table>
	</Section>
</template>

<script setup>
import { ref, onMounted, watch } from 'vue';
import Section from 'picocrank/vue/components/Section.vue';
import Table from 'picocrank/vue/components/Table.vue';
import { HistoryIcon } from '@hugeicons/core-free-icons';
import { builtPageUrl } from '../../scripts/buildUrl.js';

const props = defineProps({
	configName: {
		type: String,
		required: true
	},
	outputDir: {
		type: String,
		default: ''
	}
});

const history = ref([]);

const headers = [
	{ label: 'Time', key: 'timestamp', sortable: true },
	{ label: 'Duration', key: 'durationMs', sortable: true },
	{ label: 'Status', key: 'status', sortable: false },
	{ label: 'Built by', key: 'builtBy', sortable: false },
	{ label: 'Type', key: 'type', sortable: false },
	{ label: 'Output Size', key: 'outputSize', sortable: false },
	{ label: 'Build URL', key: 'buildUrl', sortable: false }
];

function formatBuildDuration(durationMs) {
	if (durationMs === undefined || durationMs === null) {
		return 'N/A';
	}
	const ms = typeof durationMs === 'bigint' ? Number(durationMs) : durationMs;
	if (!Number.isFinite(ms) || ms < 0) {
		return 'N/A';
	}
	if (ms < 1000) {
		return `${ms} ms`;
	}
	const sec = ms / 1000;
	if (sec < 60) {
		return sec < 10 ? `${sec.toFixed(1)} s` : `${Math.round(sec)} s`;
	}
	const min = Math.floor(sec / 60);
	const remSec = Math.floor(sec % 60);
	if (min < 60) {
		return `${min}m ${remSec}s`;
	}
	const h = Math.floor(min / 60);
	const remMin = min % 60;
	return `${h}h ${remMin}m`;
}

function formatTimestamp(timestamp) {
	if (!timestamp) return 'N/A';

	// Handle bigint (from proto) or number
	const ts = typeof timestamp === 'bigint' ? Number(timestamp) : timestamp;
	const date = new Date(ts * 1000); // Convert from Unix timestamp
	const now = new Date();
	const diffMs = now - date;
	const diffMins = Math.floor(diffMs / 60000);
	const diffHours = Math.floor(diffMs / 3600000);
	const diffDays = Math.floor(diffMs / 86400000);

	if (diffMins < 1) {
		return 'Just now';
	} else if (diffMins < 60) {
		return `${diffMins} minute${diffMins === 1 ? '' : 's'} ago`;
	} else if (diffHours < 24) {
		return `${diffHours} hour${diffHours === 1 ? '' : 's'} ago`;
	} else if (diffDays < 7) {
		return `${diffDays} day${diffDays === 1 ? '' : 's'} ago`;
	} else {
		return date.toLocaleString();
	}
}

async function loadHistory() {
	try {
		const response = await window.client.getBuildHistory({
			configName: props.configName
		});

		// Process entries and construct build URLs if needed
		history.value = response.entries.map(entry => {
			const processed = { ...entry };

			// Without a URL base, link to this server. Entries record the output dir they were
			// built to; older entries fall back to the build config's current one.
			if (!processed.buildUrl) {
				processed.buildUrl = builtPageUrl('', processed.outputDir || props.outputDir);
			}

			return processed;
		});
	} catch (error) {
		console.error('Error loading build history:', error);
		history.value = [];
	}
}

onMounted(() => {
	loadHistory();
});

// Reload history when configName changes
watch(() => props.configName, () => {
	loadHistory();
});

// Expose refresh function for parent component
defineExpose({
	refresh: loadHistory
});
</script>
