<template>
  <div
    v-if="hasAnyItems"
    class="transfer-manager"
    :class="{ collapsed: !open }"
  >
    <div class="tm-card">
      <div class="tm-header" @click="toggle">
        <div class="tm-header-left">
          <i class="material-icons tm-header-icon">swap_vert</i>
          <div class="tm-title-group">
            <div class="tm-title">
              Transfers
              <span v-if="totalActiveCount > 0" class="tm-badge tm-badge--active">
                {{ totalActiveCount }} active
              </span>
              <span v-if="totalQueuedCount > 0" class="tm-badge tm-badge--queued">
                {{ totalQueuedCount }} queued
              </span>
            </div>
            <div class="tm-subtitle">
              <span v-if="uploadStore.activeUploads.size > 0">
                {{ speedText }}/s &middot; {{ formattedETA }} left &middot;
                {{ sentPercent }}%
              </span>
              <span v-else-if="transferStore.pendingCount > 0">
                Running {{ transferStore.activeTasks.length }} / max
                {{ transferStore.maxConcurrent }} concurrent
              </span>
              <span v-else>
                All transfers finished
              </span>
            </div>
          </div>
        </div>

        <div class="tm-header-actions" @click.stop>
          <span
            class="tm-concurrency-pill"
            title="Max concurrent transfers (configurable in Profile Settings)"
          >
            {{ transferStore.maxConcurrent }}x
          </span>
          <button
            v-if="hasFinishedTasks"
            class="tm-icon-btn"
            @click="clearFinished"
            title="Clear completed"
            aria-label="Clear completed"
          >
            <i class="material-icons">cleaning_services</i>
          </button>
          <button
            v-if="totalActiveCount + totalQueuedCount > 0"
            class="tm-icon-btn tm-icon-btn--danger"
            @click="abortAll"
            title="Cancel all active transfers"
            aria-label="Cancel all active transfers"
          >
            <i class="material-icons">cancel</i>
          </button>
          <button
            class="tm-icon-btn"
            @click="toggle"
            :title="open ? 'Minimize' : 'Expand'"
            :aria-label="open ? 'Minimize' : 'Expand'"
          >
            <i class="material-icons">{{
              open ? "keyboard_arrow_down" : "keyboard_arrow_up"
            }}</i>
          </button>
        </div>
      </div>

      <!-- Overall upload progress bar -->
      <div
        v-if="uploadStore.totalBytes > 0 && uploadStore.activeUploads.size > 0"
        class="tm-overall-bar"
      >
        <div
          class="tm-overall-bar-fill"
          :style="{ width: sentPercent + '%' }"
        ></div>
      </div>

      <div v-show="open" class="tm-body">
        <!-- Active Uploads -->
        <div
          v-for="upload in uploadStore.activeUploads"
          :key="'up-' + upload.path"
          class="tm-item"
        >
          <div class="tm-item-top">
            <span class="tm-kind-pill tm-kind--upload">
              <i class="material-icons">cloud_upload</i>
              Upload
            </span>
            <span class="tm-item-name" :title="upload.name">{{
              upload.name
            }}</span>
            <span class="tm-item-pct">
              {{
                Math.min(
                  100,
                  Math.round((upload.sentBytes / Math.max(1, upload.totalBytes)) * 100)
                )
              }}%
            </span>
          </div>

          <div class="tm-item-meta">
            <span class="tm-item-dir" :title="dirOf(upload.path)">
              <i class="material-icons">folder_open</i>
              {{ dirOf(upload.path) }}
            </span>
            <span class="tm-item-stats">
              {{ formatBytes(upload.sentBytes) }} /
              {{ formatBytes(upload.totalBytes) }}
            </span>
          </div>

          <div class="tm-progress">
            <div
              class="tm-progress-fill"
              :style="{
                width:
                  Math.min(
                    100,
                    (upload.sentBytes / Math.max(1, upload.totalBytes)) * 100
                  ) + '%',
              }"
            ></div>
          </div>
        </div>

        <!-- Queued / Active / Completed Server Transfers (Copy, Move, Extract) -->
        <div
          v-for="task in transferStore.tasks"
          :key="task.id"
          class="tm-item"
          :class="'tm-status--' + task.status"
        >
          <div class="tm-item-top">
            <span class="tm-kind-pill" :class="'tm-kind--' + task.kind">
              <i class="material-icons">{{ kindIcon(task.kind) }}</i>
              {{ kindLabel(task.kind) }}
            </span>
            <span class="tm-item-name" :title="task.name">{{ task.name }}</span>
            <span class="tm-status-text">{{ statusLabel(task) }}</span>
            <button
              v-if="task.status === 'active' || task.status === 'queued'"
              class="tm-item-btn"
              @click="transferStore.cancelTask(task.id)"
              title="Cancel"
            >
              <i class="material-icons">close</i>
            </button>
            <button
              v-else
              class="tm-item-btn"
              @click="transferStore.removeTask(task.id)"
              title="Dismiss"
            >
              <i class="material-icons">close</i>
            </button>
          </div>

          <div class="tm-item-meta">
            <span
              class="tm-item-dir"
              :title="`${task.sourceDir} → ${task.destDir}`"
            >
              <i class="material-icons">drive_file_move</i>
              {{ shortPath(task.sourceDir) }} &rarr;
              {{ shortPath(task.destDir) }}
            </span>
            <span class="tm-item-stats">
              <template v-if="task.speedBytesPerSec > 0">
                {{ formatBytes(task.speedBytesPerSec) }}/s &middot;
              </template>
              <template v-if="task.startedAt">
                {{ formatElapsed(task) }}
              </template>
              <template v-else-if="task.status === 'queued'">
                Waiting in queue
              </template>
            </span>
          </div>

          <div v-if="task.detail" class="tm-item-detail">
            {{ task.detail }}
          </div>
          <div v-if="task.error" class="tm-item-error">
            {{ formatError(task.error) }}
          </div>

          <div class="tm-progress">
            <div
              v-if="task.status === 'active'"
              class="tm-progress-fill tm-progress-fill--indeterminate"
            ></div>
            <div
              v-else-if="task.status === 'completed'"
              class="tm-progress-fill tm-progress-fill--done"
              style="width: 100%"
            ></div>
            <div
              v-else-if="task.status === 'failed'"
              class="tm-progress-fill tm-progress-fill--error"
              style="width: 100%"
            ></div>
            <div v-else class="tm-progress-fill" style="width: 0%"></div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useUploadStore } from "@/stores/upload";
import { useTransferStore, type TransferKind, type TransferTask } from "@/stores/transfers";
import { storeToRefs } from "pinia";
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { filesize } from "filesize";
import buttons from "@/utils/buttons";

const uploadStore = useUploadStore();
const transferStore = useTransferStore();

const { sentBytes, totalBytes } = storeToRefs(uploadStore);

const open = ref<boolean>(true);
const speed = ref<number>(0);
const eta = ref<number>(Infinity);
const nowTick = ref<number>(Date.now());

let tickTimer: number | null = null;
let lastSpeedUpdate = 0;
let recentSpeeds: number[] = [];

onMounted(() => {
  tickTimer = window.setInterval(() => {
    nowTick.value = Date.now();
  }, 1000);
});

onUnmounted(() => {
  if (tickTimer !== null) {
    clearInterval(tickTimer);
  }
});

const hasAnyItems = computed(
  () =>
    uploadStore.activeUploads.size > 0 ||
    uploadStore.pendingUploadCount > 0 ||
    transferStore.tasks.length > 0
);

const totalActiveCount = computed(
  () => uploadStore.activeUploads.size + transferStore.activeTasks.length
);

const totalQueuedCount = computed(() => {
  const queuedUploads = Math.max(
    0,
    uploadStore.pendingUploadCount - uploadStore.activeUploads.size
  );
  return queuedUploads + transferStore.queuedTasks.length;
});

const hasFinishedTasks = computed(() =>
  transferStore.tasks.some(
    (t) =>
      t.status === "completed" ||
      t.status === "failed" ||
      t.status === "cancelled"
  )
);

const sentPercent = computed(() => {
  if (!uploadStore.totalBytes) return "0";
  return Math.min(
    100,
    (uploadStore.sentBytes / uploadStore.totalBytes) * 100
  ).toFixed(1);
});

const speedText = computed(() => formatBytes(speed.value));

const formattedETA = computed(() => {
  if (!eta.value || eta.value === Infinity || isNaN(eta.value)) {
    return "--";
  }
  const totalSec = Math.max(0, Math.round(eta.value));
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
});

watch(sentBytes, (val, oldVal) => {
  const now = Date.now();
  if (lastSpeedUpdate === 0) {
    lastSpeedUpdate = now;
    return;
  }
  const dt = (now - lastSpeedUpdate) / 1000;
  if (dt < 0.25) return;
  const delta = Math.max(0, val - oldVal);
  const currentSpeed = delta / dt;
  recentSpeeds.push(currentSpeed);
  if (recentSpeeds.length > 5) recentSpeeds.shift();
  speed.value =
    recentSpeeds.reduce((a, b) => a + b, 0) / recentSpeeds.length;
  eta.value =
    speed.value > 0
      ? Math.max(0, (totalBytes.value - val) / speed.value)
      : Infinity;
  lastSpeedUpdate = now;
});

watch(
  () => uploadStore.activeUploads.size,
  (size) => {
    if (size === 0) {
      speed.value = 0;
      eta.value = Infinity;
      lastSpeedUpdate = 0;
      recentSpeeds = [];
    }
  }
);

function toggle() {
  open.value = !open.value;
}

function abortAll() {
  if (
    confirm(
      "Cancel all active and queued transfers? Running uploads and tasks will be aborted."
    )
  ) {
    uploadStore.abort();
    transferStore.cancelAll();
    buttons.done("upload");
  }
}

function clearFinished() {
  transferStore.clearFinished();
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  return String(filesize(bytes, { standard: "jedec", round: 1 }));
}

function dirOf(path: string): string {
  const clean = decodeURIComponent(path).replace(/^\/files/, "");
  const idx = clean.lastIndexOf("/");
  if (idx <= 0) return "/";
  return clean.slice(0, idx);
}

function shortPath(p: string): string {
  if (!p || p === "/") return "/";
  const clean = decodeURIComponent(p).replace(/^\/files/, "");
  return clean || "/";
}

function kindIcon(kind: TransferKind): string {
  switch (kind) {
    case "copy":
      return "content_copy";
    case "move":
      return "drive_file_move";
    case "extract":
      return "unarchive";
  }
}

function kindLabel(kind: TransferKind): string {
  switch (kind) {
    case "copy":
      return "Copy";
    case "move":
      return "Move";
    case "extract":
      return "Extract";
  }
}

function statusLabel(task: TransferTask): string {
  switch (task.status) {
    case "queued":
      return "Queued";
    case "active":
      return "Working...";
    case "completed":
      return "Done";
    case "failed":
      return "Failed";
    case "cancelled":
      return "Cancelled";
  }
}

function formatElapsed(task: TransferTask): string {
  if (!task.startedAt) return "";
  const end = task.finishedAt ?? nowTick.value;
  const sec = Math.max(0, Math.floor((end - task.startedAt) / 1000));
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return m > 0 ? `${m}m ${s}s` : `${s}s`;
}

function formatError(raw: string): string {
  if (!raw) return "";
  const trimmed = raw.trim();
  if (trimmed.startsWith("<!DOCTYPE") || trimmed.startsWith("<html")) {
    const titleMatch = trimmed.match(/<title[^>]*>([^<]+)<\/title>/i);
    if (titleMatch?.[1]) {
      return `Gateway error: ${titleMatch[1].trim()}`;
    }
    return "Server/proxy returned an HTML error page (check reverse proxy timeout)";
  }
  return trimmed.length > 220 ? trimmed.slice(0, 220) + "…" : trimmed;
}
</script>

<style scoped>
.transfer-manager {
  position: fixed;
  bottom: 1rem;
  right: 1rem;
  width: 26rem;
  max-width: calc(100vw - 2rem);
  z-index: 9999;
  font-size: 0.875rem;
}

.tm-card {
  background: var(--surfacePrimary);
  border: 1px solid var(--borderSecondary);
  border-radius: 12px;
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.45);
  overflow: hidden;
  backdrop-filter: blur(14px);
}

.tm-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.75rem 0.9rem;
  cursor: pointer;
  background: linear-gradient(
    90deg,
    rgba(170, 92, 195, 0.16),
    rgba(0, 164, 220, 0.16)
  );
  border-bottom: 1px solid var(--divider);
  gap: 0.5rem;
}

.tm-header-left {
  display: flex;
  align-items: center;
  gap: 0.6rem;
  min-width: 0;
}

.tm-header-icon {
  color: var(--accent, #00a4dc);
  font-size: 1.35rem;
}

.tm-title-group {
  min-width: 0;
}

.tm-title {
  font-weight: 600;
  color: var(--textSecondary);
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}

.tm-subtitle {
  font-size: 0.75rem;
  color: var(--textPrimary);
  margin-top: 0.1rem;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tm-badge {
  font-size: 0.7rem;
  padding: 0.1rem 0.45rem;
  border-radius: 999px;
  font-weight: 600;
}

.tm-badge--active {
  background: rgba(0, 164, 220, 0.22);
  color: #38c4f4;
}

.tm-badge--queued {
  background: rgba(170, 92, 195, 0.22);
  color: #cf8de6;
}

.tm-header-actions {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex-shrink: 0;
}

.tm-concurrency-pill {
  font-size: 0.7rem;
  font-weight: 700;
  padding: 0.15rem 0.45rem;
  border-radius: 6px;
  background: var(--surfaceSecondary);
  color: var(--textSecondary);
  margin-right: 0.15rem;
}

.tm-icon-btn {
  background: transparent;
  border: 0;
  color: var(--textSecondary);
  cursor: pointer;
  padding: 0.25rem;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background 0.15s ease;
}

.tm-icon-btn:hover {
  background: var(--hover);
}

.tm-icon-btn--danger:hover {
  color: var(--red);
}

.tm-icon-btn .material-icons {
  font-size: 1.1rem;
}

.tm-overall-bar {
  height: 3px;
  background: var(--surfaceSecondary);
  width: 100%;
}

.tm-overall-bar-fill {
  height: 100%;
  background: linear-gradient(90deg, #aa5cc3, #00a4dc);
  transition: width 0.25s ease;
}

.tm-body {
  max-height: 22rem;
  overflow-y: auto;
  padding: 0.5rem 0.75rem;
  display: flex;
  flex-direction: column;
  gap: 0.6rem;
}

.tm-item {
  background: var(--surfaceSecondary);
  border-radius: 8px;
  padding: 0.55rem 0.65rem;
  border: 1px solid var(--borderPrimary);
}

.tm-item-top {
  display: flex;
  align-items: center;
  gap: 0.45rem;
}

.tm-kind-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.2rem;
  font-size: 0.68rem;
  font-weight: 600;
  padding: 0.12rem 0.4rem;
  border-radius: 5px;
  flex-shrink: 0;
  text-transform: uppercase;
}

.tm-kind-pill .material-icons {
  font-size: 0.85rem;
}

.tm-kind--upload {
  background: rgba(0, 164, 220, 0.2);
  color: #38c4f4;
}

.tm-kind--copy {
  background: rgba(46, 204, 113, 0.2);
  color: #2ecc71;
}

.tm-kind--move {
  background: rgba(253, 188, 75, 0.2);
  color: #fdbc4b;
}

.tm-kind--extract {
  background: rgba(170, 92, 195, 0.22);
  color: #d696eb;
}

.tm-item-name {
  flex: 1;
  min-width: 0;
  font-weight: 500;
  color: var(--textSecondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tm-item-pct,
.tm-status-text {
  font-size: 0.72rem;
  font-weight: 600;
  color: var(--textPrimary);
  flex-shrink: 0;
}

.tm-status--completed .tm-status-text {
  color: #2ecc71;
}

.tm-status--failed .tm-status-text {
  color: var(--red);
}

.tm-item-btn {
  background: transparent;
  border: 0;
  color: var(--textPrimary);
  cursor: pointer;
  padding: 0.1rem;
  display: inline-flex;
  border-radius: 4px;
}

.tm-item-btn:hover {
  color: var(--textSecondary);
  background: var(--hover);
}

.tm-item-btn .material-icons {
  font-size: 0.95rem;
}

.tm-item-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  margin-top: 0.3rem;
  font-size: 0.72rem;
  color: var(--textPrimary);
}

.tm-item-dir {
  display: inline-flex;
  align-items: center;
  gap: 0.25rem;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tm-item-dir .material-icons {
  font-size: 0.85rem;
  flex-shrink: 0;
}

.tm-item-stats {
  flex-shrink: 0;
  white-space: nowrap;
}

.tm-item-detail {
  font-size: 0.72rem;
  color: #2ecc71;
  margin-top: 0.2rem;
}

.tm-item-error {
  font-size: 0.72rem;
  color: var(--red);
  margin-top: 0.2rem;
  word-break: break-word;
}

.tm-progress {
  height: 4px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.08);
  margin-top: 0.4rem;
  overflow: hidden;
}

.tm-progress-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, #aa5cc3, #00a4dc);
  transition: width 0.25s ease;
}

.tm-progress-fill--done {
  background: #2ecc71;
}

.tm-progress-fill--error {
  background: var(--red);
}

.tm-progress-fill--indeterminate {
  width: 45%;
  animation: tm-slide 1.2s infinite ease-in-out;
}

@keyframes tm-slide {
  0% {
    transform: translateX(-100%);
  }
  100% {
    transform: translateX(260%);
  }
}

@media (max-width: 736px) {
  .transfer-manager {
    left: 0.5rem;
    right: 0.5rem;
    bottom: calc(0.5rem + env(safe-area-inset-bottom, 0px));
    width: auto;
    max-width: none;
  }

  .tm-body {
    max-height: 40vh;
  }

  .tm-icon-btn {
    min-width: 36px;
    min-height: 36px;
  }
}
</style>
