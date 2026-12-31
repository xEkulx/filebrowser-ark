<template>
  <div class="card floating">
    <div class="card-title">
      <h2>Extract Archive</h2>
    </div>

    <div class="card-content">
      <p>
        Choose where to extract
        <strong>{{ targetLabel }}</strong
        >:
      </p>

      <div class="extract-options">
        <label class="extract-option">
          <input type="checkbox" v-model="createSubfolder" />
          <span>Extract into subfolder (recommended)</span>
        </label>
        <label v-if="user?.perm.modify" class="extract-option">
          <input type="checkbox" v-model="overwrite" />
          <span>Overwrite existing files</span>
        </label>
      </div>

      <file-list
        ref="fileList"
        @update:selected="(val: string) => (dest = val)"
        tabindex="1"
      />
    </div>

    <div
      class="card-action"
      style="display: flex; align-items: center; justify-content: space-between"
    >
      <template v-if="user?.perm.create">
        <button
          class="button button--flat"
          @click="fileList?.createDir()"
          :aria-label="t('sidebar.newFolder')"
          :title="t('sidebar.newFolder')"
        >
          <span>{{ t("sidebar.newFolder") }}</span>
        </button>
      </template>
      <div>
        <button
          class="button button--flat button--grey"
          @click="layoutStore.closeHovers()"
          :aria-label="t('buttons.cancel')"
          :title="t('buttons.cancel')"
          tabindex="3"
        >
          {{ t("buttons.cancel") }}
        </button>
        <button
          id="focus-prompt"
          class="button button--flat"
          @click="startExtract"
          aria-label="Extract"
          title="Extract"
          tabindex="2"
        >
          Extract
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from "vue";
import { useRoute } from "vue-router";
import { useI18n } from "vue-i18n";
import { useFileStore } from "@/stores/file";
import { useLayoutStore } from "@/stores/layout";
import { useAuthStore } from "@/stores/auth";
import { useTransferStore } from "@/stores/transfers";
import { files as api } from "@/api";
import { removePrefix } from "@/api/utils";
import { filesize } from "filesize";
import FileList from "./FileList.vue";

const { t } = useI18n();
const route = useRoute();
const fileStore = useFileStore();
const layoutStore = useLayoutStore();
const authStore = useAuthStore();
const transferStore = useTransferStore();

const fileList = ref<any>(null);
const dest = ref<string>(route.path);
const createSubfolder = ref<boolean>(true);
const overwrite = ref<boolean>(false);

const user = computed(() => authStore.user);

const selectedArchives = computed(() => {
  if (!fileStore.req?.items) return [];
  return fileStore.selected
    .map((idx) => fileStore.req!.items[idx])
    .filter((item) => item && !item.isDir);
});

const targetLabel = computed(() => {
  if (selectedArchives.value.length === 1) {
    return selectedArchives.value[0].name;
  }
  return `${selectedArchives.value.length} archives`;
});

function startExtract() {
  const archives = selectedArchives.value;
  if (archives.length === 0) {
    layoutStore.closeHovers();
    return;
  }

  const destPath = removePrefix(dest.value || route.path) || "/";
  const sourceDir = route.path;
  const sub = createSubfolder.value;
  const ovw = overwrite.value;

  layoutStore.closeHovers();

  for (const item of archives) {
    transferStore.enqueue({
      kind: "extract",
      name: item.name,
      sourceDir,
      destDir: destPath,
      totalBytes: item.size || 0,
      run: async (signal, update) => {
        let lastBytes = 0;
        let lastTime = Date.now();
        const res = await api.extract(
          item.url,
          {
            destination: destPath,
            createSubfolder: sub,
            overwrite: ovw,
          },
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
            const extractedStr = filesize(progress.bytesExtracted || 0, {
              standard: "jedec",
              round: 1,
            });
            update({
              transferredBytes: progress.bytesExtracted || 0,
              ...(speed > 0 ? { speedBytesPerSec: speed } : {}),
              detail: progress.currentFile
                ? `Extracting ${progress.currentFile} (${extractedStr})`
                : `Extracted ${extractedStr}...`,
            });
          }
        );
        const sizeStr = filesize(res.bytesExtracted || 0, {
          standard: "jedec",
          round: 1,
        });
        return `Extracted ${res.filesExtracted} file(s) (${sizeStr}) to ${res.destination}`;
      },
    });
  }
}
</script>

<style scoped>
.extract-options {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  margin-bottom: 0.9rem;
}

.extract-option {
  display: inline-flex;
  align-items: center;
  gap: 0.5rem;
  cursor: pointer;
  color: var(--textSecondary);
  font-size: 0.9rem;
}
</style>
