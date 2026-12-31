import { defineStore } from "pinia";
import { ref } from "vue";

export interface FolderTab {
  id: string;
  path: string;
  label: string;
}

let nextTabId = 1;

function labelFromPath(path: string): string {
  const clean = decodeURIComponent(path).replace(/^\/files\/?/, "").replace(/\/+$/, "");
  if (!clean) return "Home";
  const parts = clean.split("/");
  return parts[parts.length - 1] || "Home";
}

export const useTabsStore = defineStore("tabs", () => {
  const tabs = ref<FolderTab[]>([
    { id: "tab-0", path: "/files/", label: "Home" },
  ]);
  const activeTabId = ref<string>("tab-0");
  const splitOpen = ref<boolean>(false);
  const secondPanePath = ref<string>("/files/");
  const secondPaneReloadTrigger = ref<number>(0);

  function syncActiveTab(path: string) {
    if (!path.startsWith("/files")) return;
    const normalized = path.endsWith("/") ? path : path;
    const current = tabs.value.find((t) => t.id === activeTabId.value);
    if (current) {
      current.path = normalized;
      current.label = labelFromPath(normalized);
    } else if (tabs.value.length > 0) {
      activeTabId.value = tabs.value[0].id;
      tabs.value[0].path = normalized;
      tabs.value[0].label = labelFromPath(normalized);
    } else {
      openTab(normalized);
    }
  }

  function openTab(path: string): FolderTab {
    const normalized = path.startsWith("/files") ? path : `/files${path.startsWith("/") ? "" : "/"}${path}`;
    const tab: FolderTab = {
      id: `tab-${nextTabId++}`,
      path: normalized,
      label: labelFromPath(normalized),
    };
    tabs.value.push(tab);
    activeTabId.value = tab.id;
    return tab;
  }

  function selectTab(id: string): FolderTab | undefined {
    const tab = tabs.value.find((t) => t.id === id);
    if (tab) {
      activeTabId.value = tab.id;
    }
    return tab;
  }

  function closeTab(id: string): FolderTab | undefined {
    if (tabs.value.length <= 1) return tabs.value[0];
    const idx = tabs.value.findIndex((t) => t.id === id);
    if (idx === -1) return undefined;
    tabs.value.splice(idx, 1);
    if (activeTabId.value === id) {
      const next = tabs.value[Math.max(0, idx - 1)];
      activeTabId.value = next.id;
      return next;
    }
    return undefined;
  }

  function toggleSplit(initialPath?: string) {
    splitOpen.value = !splitOpen.value;
    if (splitOpen.value && initialPath) {
      secondPanePath.value = initialPath.startsWith("/files")
        ? initialPath
        : "/files/";
    }
  }

  function openInSecondPane(path: string) {
    secondPanePath.value = path.startsWith("/files")
      ? path
      : `/files${path.startsWith("/") ? "" : "/"}${path}`;
    splitOpen.value = true;
  }

  function reloadSecondPane() {
    secondPaneReloadTrigger.value++;
  }

  return {
    tabs,
    activeTabId,
    splitOpen,
    secondPanePath,
    secondPaneReloadTrigger,
    syncActiveTab,
    openTab,
    selectTab,
    closeTab,
    toggleSplit,
    openInSecondPane,
    reloadSecondPane,
  };
});
