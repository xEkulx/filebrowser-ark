<template>
  <div class="folder-tabs-bar">
    <div class="tabs-scroll">
      <div
        v-for="tab in tabsStore.tabs"
        :key="tab.id"
        class="folder-tab"
        :class="{ active: tab.id === tabsStore.activeTabId }"
        @click="activateTab(tab.id)"
        :title="tab.path.replace(/^\/files/, '') || '/'"
      >
        <i class="material-icons tab-icon">folder</i>
        <span class="tab-label">{{ tab.label }}</span>
        <button
          v-if="tabsStore.tabs.length > 1"
          class="tab-close"
          @click.stop="removeTab(tab.id)"
          title="Close tab"
          aria-label="Close tab"
        >
          <i class="material-icons">close</i>
        </button>
      </div>

      <button
        class="tab-add-btn"
        @click="addTab"
        title="Open new folder tab"
        aria-label="Open new folder tab"
      >
        <i class="material-icons">add</i>
      </button>
    </div>

    <div class="tabs-actions">
      <button
        class="split-toggle-btn"
        :class="{ active: tabsStore.splitOpen }"
        @click="toggleSplitView"
        :title="
          tabsStore.splitOpen
            ? 'Close Split-Screen Dual Pane'
            : 'Open Split-Screen Dual Pane (view two folders side-by-side)'
        "
      >
        <i class="material-icons">vertical_split</i>
        <span>{{ tabsStore.splitOpen ? "Dual Pane On" : "Dual Pane" }}</span>
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useRoute, useRouter } from "vue-router";
import { useTabsStore } from "@/stores/tabs";

const route = useRoute();
const router = useRouter();
const tabsStore = useTabsStore();

function activateTab(id: string) {
  const tab = tabsStore.selectTab(id);
  if (tab && tab.path !== route.path) {
    router.push({ path: tab.path });
  }
}

function addTab() {
  const tab = tabsStore.openTab(route.path.startsWith("/files") ? route.path : "/files/");
  if (tab.path !== route.path) {
    router.push({ path: tab.path });
  }
}

function removeTab(id: string) {
  const next = tabsStore.closeTab(id);
  if (next && next.path !== route.path) {
    router.push({ path: next.path });
  }
}

function toggleSplitView() {
  tabsStore.toggleSplit(route.path.startsWith("/files") ? route.path : "/files/");
}
</script>

<style scoped>
.folder-tabs-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  padding: 0.35rem 0.85rem;
  background: var(--surfacePrimary);
  border-bottom: 1px solid var(--divider);
  min-height: 2.5rem;
}

.tabs-scroll {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
  flex: 1;
  min-width: 0;
  scrollbar-width: thin;
}

.folder-tab {
  display: inline-flex;
  align-items: center;
  gap: 0.4rem;
  padding: 0.3rem 0.65rem;
  border-radius: 8px;
  background: var(--surfaceSecondary);
  color: var(--textPrimary);
  cursor: pointer;
  font-size: 0.82rem;
  max-width: 13rem;
  border: 1px solid transparent;
  transition: all 0.15s ease;
  flex-shrink: 0;
}

.folder-tab:hover {
  color: var(--textSecondary);
  border-color: var(--borderSecondary);
}

.folder-tab.active {
  background: linear-gradient(
    90deg,
    rgba(170, 92, 195, 0.22),
    rgba(0, 164, 220, 0.22)
  );
  border-color: rgba(0, 164, 220, 0.5);
  color: var(--textSecondary);
  font-weight: 600;
}

.tab-icon {
  font-size: 1rem;
  color: #00a4dc;
}

.tab-label {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tab-close {
  background: transparent;
  border: 0;
  color: inherit;
  cursor: pointer;
  padding: 0.08rem;
  display: inline-flex;
  border-radius: 4px;
  opacity: 0.7;
}

.tab-close:hover {
  opacity: 1;
  background: var(--hover);
}

.tab-close .material-icons {
  font-size: 0.9rem;
}

.tab-add-btn {
  background: transparent;
  border: 1px dashed var(--borderSecondary);
  color: var(--textPrimary);
  cursor: pointer;
  width: 1.85rem;
  height: 1.85rem;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: all 0.15s ease;
}

.tab-add-btn:hover {
  color: var(--textSecondary);
  border-color: #00a4dc;
  background: rgba(0, 164, 220, 0.1);
}

.tab-add-btn .material-icons {
  font-size: 1.05rem;
}

.tabs-actions {
  flex-shrink: 0;
}

.split-toggle-btn {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.32rem 0.7rem;
  border-radius: 8px;
  border: 1px solid var(--borderSecondary);
  background: var(--surfaceSecondary);
  color: var(--textSecondary);
  cursor: pointer;
  font-size: 0.8rem;
  font-weight: 600;
  transition: all 0.15s ease;
}

.split-toggle-btn:hover {
  border-color: #00a4dc;
}

.split-toggle-btn.active {
  background: linear-gradient(90deg, #aa5cc3, #00a4dc);
  border-color: transparent;
  color: #ffffff;
}

.split-toggle-btn .material-icons {
  font-size: 1rem;
}

@media (max-width: 520px) {
  .folder-tabs-bar {
    padding: 0.35rem 0.5rem;
  }

  .split-toggle-btn span {
    display: none;
  }

  .split-toggle-btn {
    padding: 0.35rem 0.5rem;
  }
}
</style>
