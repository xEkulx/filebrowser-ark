import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useAuthStore } from "./auth";
import { useFileStore } from "./file";

export type TransferKind = "copy" | "move" | "extract";
export type TransferStatus =
  | "queued"
  | "active"
  | "completed"
  | "failed"
  | "cancelled";

export interface TransferTask {
  id: string;
  kind: TransferKind;
  name: string;
  sourceDir: string;
  destDir: string;
  status: TransferStatus;
  totalBytes: number;
  transferredBytes: number;
  speedBytesPerSec: number;
  startedAt: number | null;
  finishedAt: number | null;
  error?: string;
  detail?: string;
  _run: (signal: AbortSignal, update: (patch: Partial<TransferTask>) => void) => Promise<string | void>;
  _abortController?: AbortController;
}

let nextTaskId = 1;

export const useTransferStore = defineStore("transfers", () => {
  const tasks = ref<TransferTask[]>([]);
  const panelOpen = ref<boolean>(true);
  const panelVisible = ref<boolean>(false);

  const maxConcurrent = computed<number>(() => {
    const authStore = useAuthStore();
    const val = authStore.user?.maxConcurrentTransfers ?? 1;
    return Math.max(1, Math.min(10, val || 1));
  });

  const activeTasks = computed(() =>
    tasks.value.filter((t) => t.status === "active")
  );
  const queuedTasks = computed(() =>
    tasks.value.filter((t) => t.status === "queued")
  );
  const pendingCount = computed(
    () => activeTasks.value.length + queuedTasks.value.length
  );

  const enqueue = (opts: {
    kind: TransferKind;
    name: string;
    sourceDir: string;
    destDir: string;
    totalBytes?: number;
    run: (
      signal: AbortSignal,
      update: (patch: Partial<TransferTask>) => void
    ) => Promise<string | void>;
  }): string => {
    const id = `tx-${Date.now()}-${nextTaskId++}`;
    const task: TransferTask = {
      id,
      kind: opts.kind,
      name: opts.name,
      sourceDir: opts.sourceDir,
      destDir: opts.destDir,
      status: "queued",
      totalBytes: opts.totalBytes || 0,
      transferredBytes: 0,
      speedBytesPerSec: 0,
      startedAt: null,
      finishedAt: null,
      _run: opts.run,
    };

    tasks.value.unshift(task);
    panelVisible.value = true;
    panelOpen.value = true;
    processQueue();
    return id;
  };

  const processQueue = () => {
    const limit = maxConcurrent.value;
    while (activeTasks.value.length < limit) {
      // Pick oldest queued task (FIFO)
      const next = [...tasks.value]
        .reverse()
        .find((t) => t.status === "queued");
      if (!next) break;
      runTask(next);
    }
  };

  const runTask = async (task: TransferTask) => {
    task.status = "active";
    task.startedAt = Date.now();
    const controller = new AbortController();
    task._abortController = controller;

    const update = (patch: Partial<TransferTask>) => {
      Object.assign(task, patch);
    };

    try {
      const detail = await task._run(controller.signal, update);
      if (task.status === "active") {
        task.status = "completed";
        task.finishedAt = Date.now();
        if (task.totalBytes > 0) {
          task.transferredBytes = task.totalBytes;
          const elapsedSec = Math.max(
            0.1,
            (task.finishedAt - (task.startedAt || task.finishedAt)) / 1000
          );
          task.speedBytesPerSec = task.totalBytes / elapsedSec;
        }
        if (detail) {
          task.detail = detail;
        }
        // Trigger file listing refresh
        const fileStore = useFileStore();
        fileStore.reload = true;
      }
    } catch (err: any) {
      if (controller.signal.aborted || err?.name === "AbortError") {
        task.status = "cancelled";
      } else {
        task.status = "failed";
        task.error = err?.message || String(err);
      }
      task.finishedAt = Date.now();
    } finally {
      task._abortController = undefined;
      processQueue();
    }
  };

  const cancelTask = (id: string) => {
    const task = tasks.value.find((t) => t.id === id);
    if (!task) return;
    if (task.status === "queued") {
      task.status = "cancelled";
      task.finishedAt = Date.now();
    } else if (task.status === "active") {
      task._abortController?.abort();
      task.status = "cancelled";
      task.finishedAt = Date.now();
    }
    processQueue();
  };

  const cancelAll = () => {
    for (const task of tasks.value) {
      if (task.status === "queued" || task.status === "active") {
        task._abortController?.abort();
        task.status = "cancelled";
        task.finishedAt = Date.now();
      }
    }
  };

  const removeTask = (id: string) => {
    tasks.value = tasks.value.filter((t) => t.id !== id);
  };

  const clearFinished = () => {
    tasks.value = tasks.value.filter(
      (t) => t.status === "active" || t.status === "queued"
    );
  };

  return {
    tasks,
    panelOpen,
    panelVisible,
    maxConcurrent,
    activeTasks,
    queuedTasks,
    pendingCount,
    enqueue,
    cancelTask,
    cancelAll,
    removeTask,
    clearFinished,
  };
});
