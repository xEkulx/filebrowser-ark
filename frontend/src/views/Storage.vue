<template>
  <div class="storage-view">
    <header-bar showMenu showLogo>
      <title>Storage &amp; Resources</title>
      <template #actions>
        <action
          icon="refresh"
          label="Refresh"
          @action="loadStorage"
        />
      </template>
    </header-bar>

    <div class="storage-container">
      <div class="storage-header">
        <div>
          <h1>Storage &amp; System Resources</h1>
          <p class="storage-subtitle">
            Monitor available drive space and server memory before queuing large transfers or extractions.
          </p>
        </div>
        <button class="button button--flat" @click="loadStorage" :disabled="loading">
          <i class="material-icons" style="vertical-align: middle; font-size: 1.1rem; margin-right: 0.35rem;">refresh</i>
          Refresh
        </button>
      </div>

      <div v-if="loading && !overview" class="storage-loading">
        <div class="spinner">
          <div class="bounce1"></div>
          <div class="bounce2"></div>
          <div class="bounce3"></div>
        </div>
      </div>

      <div v-else-if="error" class="storage-error card">
        <div class="card-content">
          <i class="material-icons">error_outline</i>
          <span>{{ error }}</span>
        </div>
      </div>

      <template v-else-if="overview">
        <!-- Summary Strip -->
        <div class="summary-grid">
          <div class="summary-card">
            <div class="summary-icon summary-icon--blue">
              <i class="material-icons">storage</i>
            </div>
            <div class="summary-info">
              <span class="summary-label">Total Space</span>
              <span class="summary-value">{{ formatBytes(totalSpace) }}</span>
              <span class="summary-meta">{{ overview.drives.length }} mounted drive(s)</span>
            </div>
          </div>

          <div class="summary-card">
            <div class="summary-icon summary-icon--green">
              <i class="material-icons">check_circle</i>
            </div>
            <div class="summary-info">
              <span class="summary-label">Total Free</span>
              <span class="summary-value">{{ formatBytes(totalFree) }}</span>
              <span class="summary-meta">{{ freePercent }}% available</span>
            </div>
          </div>

          <div class="summary-card">
            <div class="summary-icon summary-icon--purple">
              <i class="material-icons">pie_chart</i>
            </div>
            <div class="summary-info">
              <span class="summary-label">Total Used</span>
              <span class="summary-value">{{ formatBytes(totalUsed) }}</span>
              <span class="summary-meta">{{ usedPercent }}% utilized</span>
            </div>
          </div>

          <div v-if="overview.memory" class="summary-card">
            <div
              class="summary-icon"
              :class="
                overview.memory.usedPercent > 85
                  ? 'summary-icon--red'
                  : 'summary-icon--cyan'
              "
            >
              <i class="material-icons">memory</i>
            </div>
            <div class="summary-info">
              <span class="summary-label">Server RAM</span>
              <span class="summary-value">
                {{ formatBytes(overview.memory.used) }} /
                {{ formatBytes(overview.memory.total) }}
              </span>
              <span class="summary-meta">
                {{ overview.memory.usedPercent.toFixed(1) }}% used &middot;
                {{ formatBytes(overview.memory.available) }} free
              </span>
            </div>
          </div>
        </div>

        <!-- Drives Grid -->
        <h2 class="section-heading">Drives &amp; Mount Points</h2>
        <div class="drives-grid">
          <div
            v-for="drive in overview.drives"
            :key="drive.mountpoint + drive.device"
            class="drive-card"
          >
            <div class="drive-card-top">
              <div class="drive-title-row">
                <i class="material-icons drive-icon">dns</i>
                <div class="drive-names">
                  <div class="drive-mount" :title="drive.mountpoint">
                    {{ drive.mountpoint }}
                  </div>
                  <div class="drive-device" :title="drive.device">
                    {{ drive.device }}
                  </div>
                </div>
              </div>
              <span v-if="drive.fstype" class="drive-fstype">
                {{ drive.fstype }}
              </span>
            </div>

            <div class="drive-bar-track">
              <div
                class="drive-bar-fill"
                :class="usageLevelClass(drive.usedPercent)"
                :style="{ width: Math.min(100, drive.usedPercent).toFixed(1) + '%' }"
              ></div>
            </div>

            <div class="drive-stats-row">
              <span class="drive-free">
                <strong>{{ formatBytes(drive.free) }}</strong> free
              </span>
              <span class="drive-pct">
                {{ drive.usedPercent.toFixed(1) }}% used
              </span>
            </div>

            <div class="drive-footer">
              <span>Used: {{ formatBytes(drive.used) }}</span>
              <span>Total: {{ formatBytes(drive.total) }}</span>
            </div>
          </div>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import HeaderBar from "@/components/header/HeaderBar.vue";
import Action from "@/components/header/Action.vue";
import { files as api } from "@/api";
import type { StorageOverview } from "@/api/files";
import { filesize } from "filesize";

const overview = ref<StorageOverview | null>(null);
const loading = ref<boolean>(false);
const error = ref<string>("");
let abortController: AbortController | null = null;

const totalSpace = computed(() =>
  (overview.value?.drives ?? []).reduce((acc, d) => acc + d.total, 0)
);
const totalUsed = computed(() =>
  (overview.value?.drives ?? []).reduce((acc, d) => acc + d.used, 0)
);
const totalFree = computed(() =>
  (overview.value?.drives ?? []).reduce((acc, d) => acc + d.free, 0)
);
const usedPercent = computed(() =>
  totalSpace.value > 0
    ? ((totalUsed.value / totalSpace.value) * 100).toFixed(1)
    : "0"
);
const freePercent = computed(() =>
  totalSpace.value > 0
    ? ((totalFree.value / totalSpace.value) * 100).toFixed(1)
    : "0"
);

async function loadStorage() {
  if (abortController) abortController.abort();
  abortController = new AbortController();
  loading.value = true;
  error.value = "";
  try {
    overview.value = await api.storageOverview(abortController.signal);
  } catch (err: any) {
    if (err?.name !== "AbortError") {
      error.value = err?.message || "Failed to load storage overview";
    }
  } finally {
    loading.value = false;
  }
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  return String(filesize(bytes, { standard: "jedec", round: 1 }));
}

function usageLevelClass(pct: number): string {
  if (pct >= 90) return "drive-bar--danger";
  if (pct >= 75) return "drive-bar--warn";
  return "drive-bar--ok";
}

onMounted(loadStorage);
onUnmounted(() => {
  abortController?.abort();
});
</script>

<style scoped>
.storage-container {
  padding: 1.5rem 2rem 3rem;
  max-width: 1400px;
  margin: 0 auto;
}

.storage-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
  margin-bottom: 1.5rem;
}

.storage-header h1 {
  margin: 0;
  font-size: 1.65rem;
  color: var(--textSecondary);
}

.storage-subtitle {
  margin: 0.35rem 0 0;
  color: var(--textPrimary);
  font-size: 0.92rem;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 1rem;
  margin-bottom: 2rem;
}

.summary-card {
  background: var(--surfacePrimary);
  border: 1px solid var(--borderPrimary);
  border-radius: 12px;
  padding: 1.15rem 1.25rem;
  display: flex;
  align-items: center;
  gap: 1rem;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);
}

.summary-icon {
  width: 46px;
  height: 46px;
  border-radius: 10px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.summary-icon .material-icons {
  font-size: 1.55rem;
}

.summary-icon--blue {
  background: rgba(0, 164, 220, 0.18);
  color: #00a4dc;
}

.summary-icon--green {
  background: rgba(46, 204, 113, 0.18);
  color: #2ecc71;
}

.summary-icon--purple {
  background: rgba(170, 92, 195, 0.2);
  color: #c87de0;
}

.summary-icon--cyan {
  background: rgba(0, 164, 220, 0.18);
  color: #38c4f4;
}

.summary-icon--red {
  background: rgba(244, 67, 54, 0.2);
  color: #f44336;
}

.summary-info {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.summary-label {
  font-size: 0.78rem;
  text-transform: uppercase;
  letter-spacing: 0.04em;
  color: var(--textPrimary);
}

.summary-value {
  font-size: 1.25rem;
  font-weight: 700;
  color: var(--textSecondary);
  margin-top: 0.15rem;
}

.summary-meta {
  font-size: 0.78rem;
  color: var(--textPrimary);
  margin-top: 0.15rem;
}

.section-heading {
  font-size: 1.15rem;
  color: var(--textSecondary);
  margin: 0 0 1rem;
}

.drives-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(310px, 1fr));
  gap: 1rem;
}

.drive-card {
  background: var(--surfacePrimary);
  border: 1px solid var(--borderPrimary);
  border-radius: 12px;
  padding: 1.15rem 1.25rem;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.16);
  transition: transform 0.15s ease, border-color 0.15s ease;
}

.drive-card:hover {
  transform: translateY(-2px);
  border-color: rgba(0, 164, 220, 0.45);
}

.drive-card-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 0.75rem;
  margin-bottom: 0.9rem;
}

.drive-title-row {
  display: flex;
  align-items: center;
  gap: 0.7rem;
  min-width: 0;
}

.drive-icon {
  font-size: 1.6rem;
  color: #00a4dc;
  flex-shrink: 0;
}

.drive-names {
  min-width: 0;
}

.drive-mount {
  font-weight: 700;
  font-size: 1.02rem;
  color: var(--textSecondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.drive-device {
  font-size: 0.78rem;
  color: var(--textPrimary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.drive-fstype {
  font-size: 0.72rem;
  font-weight: 600;
  text-transform: uppercase;
  padding: 0.18rem 0.5rem;
  border-radius: 6px;
  background: var(--surfaceSecondary);
  color: var(--textSecondary);
  flex-shrink: 0;
}

.drive-bar-track {
  height: 8px;
  border-radius: 999px;
  background: var(--surfaceSecondary);
  overflow: hidden;
  margin-bottom: 0.65rem;
}

.drive-bar-fill {
  height: 100%;
  border-radius: 999px;
  transition: width 0.35s ease;
}

.drive-bar--ok {
  background: linear-gradient(90deg, #aa5cc3, #00a4dc);
}

.drive-bar--warn {
  background: linear-gradient(90deg, #f39c12, #fdbc4b);
}

.drive-bar--danger {
  background: linear-gradient(90deg, #d32f2f, #ff5252);
}

.drive-stats-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 0.88rem;
  color: var(--textSecondary);
  margin-bottom: 0.4rem;
}

.drive-pct {
  font-weight: 600;
  color: var(--textPrimary);
}

.drive-footer {
  display: flex;
  justify-content: space-between;
  font-size: 0.78rem;
  color: var(--textPrimary);
  padding-top: 0.45rem;
  border-top: 1px solid var(--divider);
}

.storage-loading {
  padding: 3rem;
  text-align: center;
}

.storage-error .card-content {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  color: var(--red);
}

@media (max-width: 736px) {
  .storage-container {
    padding: 1rem 0.9rem 5rem;
  }

  .storage-header h1 {
    font-size: 1.35rem;
  }

  .summary-grid,
  .drives-grid {
    grid-template-columns: 1fr;
  }
}
</style>
