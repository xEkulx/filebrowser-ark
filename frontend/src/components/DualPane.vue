<template>
  <aside class="dual-pane">
    <div class="dp-header">
      <div class="dp-nav-left">
        <button
          class="dp-icon-btn"
          @click="goHome"
          title="Root folder"
          aria-label="Root folder"
        >
          <i class="material-icons">home</i>
        </button>
        <button
          class="dp-icon-btn"
          @click="goUp"
          :disabled="isAtRoot"
          title="Parent folder"
          aria-label="Parent folder"
        >
          <i class="material-icons">arrow_upward</i>
        </button>
        <div class="dp-path" :title="displayPath">
          {{ displayPath }}
        </div>
      </div>

      <div class="dp-nav-right">
        <button
          class="dp-icon-btn"
          @click="syncWithMain"
          title="Match main pane folder"
        >
          <i class="material-icons">sync_alt</i>
        </button>
        <button class="dp-icon-btn" @click="loadPane" title="Refresh pane">
          <i class="material-icons">refresh</i>
        </button>
        <button
          class="dp-icon-btn"
          @click="tabsStore.splitOpen = false"
          title="Close 2nd pane"
        >
          <i class="material-icons">close</i>
        </button>
      </div>
    </div>

    <!-- Quick Transfer Bar: Move/Copy from Main Pane into this Pane -->
    <div v-if="mainSelectedCount > 0" class="dp-transfer-banner">
      <span class="dp-banner-text">
        {{ mainSelectedCount }} selected in Main Pane
      </span>
      <div class="dp-banner-actions">
        <button
          v-if="authStore.user?.perm.rename"
          class="dp-btn dp-btn--primary"
          @click="transferFromMain(false)"
          title="Move selected items from Main Pane into this folder"
        >
          <i class="material-icons">drive_file_move</i>
          Move Here
        </button>
        <button
          v-if="authStore.user?.perm.create"
          class="dp-btn"
          @click="transferFromMain(true)"
          title="Copy selected items from Main Pane into this folder"
        >
          <i class="material-icons">content_copy</i>
          Copy Here
        </button>
      </div>
    </div>

    <!-- Quick Transfer Bar: Move/Copy from this Pane into Main Pane -->
    <div v-else-if="selectedPaths.size > 0" class="dp-transfer-banner dp-transfer-banner--reverse">
      <span class="dp-banner-text">
        {{ selectedPaths.size }} selected here
      </span>
      <div class="dp-banner-actions">
        <button
          v-if="authStore.user?.perm.rename"
          class="dp-btn dp-btn--primary"
          @click="transferToMain(false)"
          title="Move selected items to Main Pane"
        >
          <i class="material-icons">west</i>
          Move to Main
        </button>
        <button
          v-if="authStore.user?.perm.create"
          class="dp-btn"
          @click="transferToMain(true)"
          title="Copy selected items to Main Pane"
        >
          <i class="material-icons">content_copy</i>
          Copy to Main
        </button>
        <button
          v-if="canExtractSelected"
          class="dp-btn"
          @click="extractSelectedInPane"
          title="Extract archive into subfolder here"
        >
          <i class="material-icons">unarchive</i>
          Extract
        </button>
      </div>
    </div>

    <!-- Pane Content -->
    <div class="dp-body">
      <div v-if="loading" class="dp-state">Loading...</div>
      <div v-else-if="error" class="dp-state dp-state--error">{{ error }}</div>
      <div v-else-if="items.length === 0" class="dp-state">Empty folder</div>
      <div v-else class="dp-list">
        <div
          v-for="item in items"
          :key="item.url"
          class="dp-item"
          :class="{ selected: selectedPaths.has(item.url) }"
          @click="toggleSelect(item.url, $event)"
          @dblclick="openItem(item)"
        >
          <input
            type="checkbox"
            class="dp-checkbox"
            :checked="selectedPaths.has(item.url)"
            @click.stop="toggleSelect(item.url, $event)"
          />
          <i class="material-icons dp-item-icon" :class="{ 'dp-item-icon--dir': item.isDir }">
            {{ itemIcon(item) }}
          </i>
          <span class="dp-item-name" :title="item.name">{{ item.name }}</span>
          <span v-if="!item.isDir" class="dp-item-size">
            {{ formatBytes(item.size) }}
          </span>
          <button
            v-if="item.isDir"
            class="dp-open-btn"
            @click.stop="openItem(item)"
            title="Open folder"
            aria-label="Open folder"
          >
            <i class="material-icons">chevron_right</i>
          </button>
        </div>
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute } from "vue-router";
import { files as api } from "@/api";
import { removePrefix } from "@/api/utils";
import { useAuthStore } from "@/stores/auth";
import { useFileStore } from "@/stores/file";
import { useTabsStore } from "@/stores/tabs";
import { useTransferStore } from "@/stores/transfers";
import { filesize } from "filesize";

const ARCHIVE_RE =
  /\.(zip|rar|7z|tar|tar\.gz|tgz|tar\.bz2|tbz2|tar\.xz|txz|tar\.zst|tar\.lz4|tar\.br|gz|bz2|xz|zst)$/i;

const route = useRoute();
const authStore = useAuthStore();
const fileStore = useFileStore();
const tabsStore = useTabsStore();
const transferStore = useTransferStore();

const loading = ref(false);
const error = ref("");
const items = ref<ResourceItem[]>([]);
const selectedPaths = ref<Set<string>>(new Set());
let controller: AbortController | null = null;

const displayPath = computed(() => {
  const p = decodeURIComponent(tabsStore.secondPanePath).replace(/^\/files/, "");
  return p || "/";
});

const isAtRoot = computed(() => displayPath.value === "/" || displayPath.value === "");

const mainSelectedCount = computed(() => fileStore.selectedCount);

const selectedItems = computed(() =>
  items.value.filter((it) => selectedPaths.value.has(it.url))
);

const canExtractSelected = computed(() => {
  if (!authStore.user?.perm.create || selectedItems.value.length === 0) return false;
  return selectedItems.value.every((it) => !it.isDir && ARCHIVE_RE.test(it.name));
});

async function loadPane() {
  if (controller) controller.abort();
  controller = new AbortController();
  loading.value = true;
  error.value = "";
  selectedPaths.value = new Set();

  try {
    const res = await api.fetch(tabsStore.secondPanePath, controller.signal);
    if (res.isDir) {
      const dirs = (res.items || []).filter((i) => i.isDir);
      const files = (res.items || []).filter((i) => !i.isDir);
      items.value = [...dirs, ...files];
    } else {
      items.value = [];
    }
  } catch (err: any) {
    if (!err?.is_canceled && err?.name !== "AbortError") {
      error.value = err?.message || "Failed to load folder";
    }
  } finally {
    loading.value = false;
  }
}

function openItem(item: ResourceItem) {
  if (item.isDir) {
    tabsStore.secondPanePath = item.url;
  }
}

function goHome() {
  tabsStore.secondPanePath = "/files/";
}

function goUp() {
  if (isAtRoot.value) return;
  const clean = tabsStore.secondPanePath.replace(/\/+$/, "");
  const idx = clean.lastIndexOf("/");
  const parent = idx <= "/files".length ? "/files/" : clean.slice(0, idx + 1);
  tabsStore.secondPanePath = parent;
}

function syncWithMain() {
  if (route.path.startsWith("/files")) {
    tabsStore.secondPanePath = route.path.endsWith("/")
      ? route.path
      : route.path + "/";
  }
}

function toggleSelect(url: string, event: MouseEvent) {
  const next = new Set(selectedPaths.value);
  if (next.has(url)) {
    next.delete(url);
  } else {
    if (!event.ctrlKey && !event.metaKey && (event.target as HTMLElement)?.tagName !== "INPUT") {
      next.clear();
    }
    next.add(url);
  }
  selectedPaths.value = next;
}

function ensureTrailingSlash(p: string): string {
  return p.endsWith("/") ? p : p + "/";
}

function transferFromMain(isCopy: boolean) {
  if (!fileStore.req?.items || fileStore.selected.length === 0) return;
  const destDir = ensureTrailingSlash(tabsStore.secondPanePath);
  const sourceDir = route.path;

  for (const idx of fileStore.selected) {
    const item = fileStore.req.items[idx];
    if (!item) continue;
    const payload = {
      from: item.url,
      to: destDir + encodeURIComponent(item.name),
      overwrite: false,
      rename: sourceDir === destDir,
    };

    transferStore.enqueue({
      kind: isCopy ? "copy" : "move",
      name: item.name,
      sourceDir,
      destDir,
      totalBytes: item.size || 0,
      run: async () => {
        if (isCopy) {
          await api.copy([payload], false, payload.rename);
        } else {
          await api.move([payload], false, false);
        }
        tabsStore.reloadSecondPane();
      },
    });
  }
  fileStore.selected = [];
}

function transferToMain(isCopy: boolean) {
  if (selectedItems.value.length === 0) return;
  const destDir = ensureTrailingSlash(
    route.path.startsWith("/files") ? route.path : "/files/"
  );
  const sourceDir = ensureTrailingSlash(tabsStore.secondPanePath);

  for (const item of selectedItems.value) {
    const payload = {
      from: item.url,
      to: destDir + encodeURIComponent(item.name),
      overwrite: false,
      rename: sourceDir === destDir,
    };

    transferStore.enqueue({
      kind: isCopy ? "copy" : "move",
      name: item.name,
      sourceDir,
      destDir,
      totalBytes: item.size || 0,
      run: async () => {
        if (isCopy) {
          await api.copy([payload], false, payload.rename);
        } else {
          await api.move([payload], false, false);
        }
        tabsStore.reloadSecondPane();
      },
    });
  }
  selectedPaths.value = new Set();
}

function extractSelectedInPane() {
  const destPath = removePrefix(tabsStore.secondPanePath) || "/";
  for (const item of selectedItems.value) {
    transferStore.enqueue({
      kind: "extract",
      name: item.name,
      sourceDir: tabsStore.secondPanePath,
      destDir: destPath,
      totalBytes: item.size || 0,
      run: async (signal, update) => {
        let lastBytes = 0;
        let lastTime = Date.now();
        const res = await api.extract(
          item.url,
          { destination: destPath, createSubfolder: true, overwrite: false },
          signal,
          (progress) => {
            const now = Date.now();
            const dt = (now - lastTime) / 1000;
            const speed =
              dt > 0.2
                ? Math.max(0, (progress.bytesExtracted - lastBytes) / dt)
                : 0;
            if (dt > 0.2) {
              lastBytes = progress.bytesExtracted;
              lastTime = now;
            }
            update({
              transferredBytes: progress.bytesExtracted || 0,
              ...(speed > 0 ? { speedBytesPerSec: speed } : {}),
              detail: progress.currentFile
                ? `Extracting ${progress.currentFile} (${formatBytes(progress.bytesExtracted)})`
                : `Extracted ${formatBytes(progress.bytesExtracted)}...`,
            });
          }
        );
        tabsStore.reloadSecondPane();
        return `Extracted ${res.filesExtracted} file(s) (${formatBytes(res.bytesExtracted)}) to ${res.destination}`;
      },
    });
  }
  selectedPaths.value = new Set();
}

function itemIcon(item: ResourceItem): string {
  if (item.isDir) return "folder";
  if (ARCHIVE_RE.test(item.name)) return "folder_zip";
  if (item.type === "video") return "movie";
  if (item.type === "audio") return "audiotrack";
  if (item.type === "image") return "image";
  return "insert_drive_file";
}

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return "0 B";
  return String(filesize(bytes, { standard: "jedec", round: 1 }));
}

watch(() => tabsStore.secondPanePath, loadPane);
watch(() => tabsStore.secondPaneReloadTrigger, loadPane);

onMounted(loadPane);
onUnmounted(() => {
  controller?.abort();
});
</script>

<style scoped>
.dual-pane {
  display: flex;
  flex-direction: column;
  border-left: 1px solid var(--divider);
  background: var(--surfacePrimary);
  min-width: 0;
  height: calc(100vh - 6.8rem);
  position: sticky;
  top: 4rem;
}

.dp-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.4rem;
  padding: 0.5rem 0.65rem;
  border-bottom: 1px solid var(--divider);
  background: var(--surfaceSecondary);
}

.dp-nav-left,
.dp-nav-right {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  min-width: 0;
}

.dp-nav-left {
  flex: 1;
}

.dp-path {
  font-size: 0.84rem;
  font-weight: 600;
  color: var(--textSecondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  margin-left: 0.25rem;
}

.dp-icon-btn {
  background: transparent;
  border: 0;
  color: var(--textSecondary);
  cursor: pointer;
  padding: 0.25rem;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.dp-icon-btn:hover:not(:disabled) {
  background: var(--hover);
}

.dp-icon-btn:disabled {
  opacity: 0.35;
  cursor: default;
}

.dp-icon-btn .material-icons {
  font-size: 1.1rem;
}

.dp-transfer-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
  padding: 0.5rem 0.75rem;
  background: linear-gradient(
    90deg,
    rgba(170, 92, 195, 0.18),
    rgba(0, 164, 220, 0.18)
  );
  border-bottom: 1px solid var(--divider);
}

.dp-banner-text {
  font-size: 0.8rem;
  font-weight: 600;
  color: var(--textSecondary);
}

.dp-banner-actions {
  display: flex;
  align-items: center;
  gap: 0.4rem;
  flex-wrap: wrap;
}

.dp-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.3rem;
  padding: 0.28rem 0.65rem;
  border-radius: 6px;
  border: 1px solid var(--borderSecondary);
  background: var(--surfacePrimary);
  color: var(--textSecondary);
  font-size: 0.78rem;
  font-weight: 600;
  cursor: pointer;
}

.dp-btn--primary {
  background: linear-gradient(90deg, #aa5cc3, #00a4dc);
  border-color: transparent;
  color: #ffffff;
}

.dp-btn .material-icons {
  font-size: 0.95rem;
}

.dp-body {
  flex: 1;
  overflow-y: auto;
  padding: 0.35rem;
}

.dp-state {
  padding: 2rem 1rem;
  text-align: center;
  color: var(--textPrimary);
  font-size: 0.88rem;
}

.dp-state--error {
  color: var(--red);
}

.dp-list {
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
}

.dp-item {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  padding: 0.45rem 0.6rem;
  border-radius: 8px;
  cursor: pointer;
  color: var(--textSecondary);
  font-size: 0.86rem;
  transition: background 0.12s ease;
}

.dp-item:hover {
  background: var(--hover);
}

.dp-item.selected {
  background: rgba(0, 164, 220, 0.2);
}

.dp-checkbox {
  cursor: pointer;
  flex-shrink: 0;
}

.dp-item-icon {
  font-size: 1.15rem;
  color: var(--textPrimary);
  flex-shrink: 0;
}

.dp-item-icon--dir {
  color: #00a4dc;
}

.dp-item-name {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dp-item-size {
  font-size: 0.76rem;
  color: var(--textPrimary);
  flex-shrink: 0;
}

.dp-open-btn {
  background: transparent;
  border: 0;
  color: var(--textPrimary);
  cursor: pointer;
  padding: 0.2rem;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.dp-open-btn:hover {
  background: var(--hover);
  color: var(--textSecondary);
}

.dp-open-btn .material-icons {
  font-size: 1.2rem;
}

@media (max-width: 960px) {
  .dual-pane {
    position: static;
    height: 55vh;
    min-height: 280px;
    border-left: 0;
    border-top: 2px solid var(--divider);
    border-radius: 10px;
    margin-top: 0.75rem;
  }

  .dp-item {
    min-height: 44px;
    padding: 0.55rem 0.65rem;
  }

  .dp-icon-btn,
  .dp-open-btn {
    min-width: 36px;
    min-height: 36px;
  }
}
</style>
