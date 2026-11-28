<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, Copy } from 'lucide-vue-next'
import { docSections, type Lang } from '../data/benchmarks'

const props = defineProps<{ lang: Lang }>()
const activeId = ref(docSections[0].id)
const copied = ref(false)

const currentDoc = computed(
  () => docSections.find((d) => d.id === activeId.value) ?? docSections[0],
)

async function copyCode() {
  try {
    await navigator.clipboard.writeText(currentDoc.value.code)
    copied.value = true
    setTimeout(() => (copied.value = false), 1600)
  } catch {
    // ignore clipboard errors
  }
}
</script>

<template>
  <section id="docs" class="scroll-mt-24 space-y-6">
    <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
      <div>
        <h2 class="text-2xl font-semibold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7] sm:text-3xl">
          {{ props.lang === 'ru' ? 'Документация' : 'Documentation' }}
        </h2>
        <p class="mt-1 text-sm text-[#6E6E73] dark:text-[#98989D]">
          {{
            props.lang === 'ru'
              ? 'Короткие примеры для быстрого старта и миграции'
              : 'Concise examples for quick start and migration'
          }}
        </p>
      </div>

      <!-- iOS Segmented Control -->
      <div class="inline-flex flex-wrap rounded-full bg-[#E5E5EA]/80 p-1 dark:bg-[#2C2C2E]">
        <button
          v-for="doc in docSections"
          :key="doc.id"
          type="button"
          @click="activeId = doc.id"
          :class="[
            'rounded-full px-3.5 py-1.5 text-xs font-medium transition-all',
            activeId === doc.id
              ? 'bg-white text-[#1D1D1F] shadow-sm dark:bg-[#636366] dark:text-white'
              : 'text-[#6E6E73] hover:text-[#1D1D1F] dark:text-[#98989D] dark:hover:text-white',
          ]"
        >
          {{ doc.tab[props.lang] }}
        </button>
      </div>
    </div>

    <!-- Clean Apple Doc Card -->
    <div class="overflow-hidden rounded-3xl border border-black/[0.05] bg-white shadow-[0_2px_12px_rgba(0,0,0,0.03)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none">
      <div class="flex items-start justify-between gap-4 border-b border-black/[0.05] px-6 py-5 dark:border-white/[0.08]">
        <div>
          <h3 class="text-base font-semibold text-[#1D1D1F] dark:text-[#F5F5F7]">
            {{ currentDoc.title[props.lang] }}
          </h3>
          <p class="mt-1 text-sm text-[#6E6E73] dark:text-[#98989D]">
            {{ currentDoc.summary[props.lang] }}
          </p>
        </div>

        <button
          type="button"
          @click="copyCode"
          class="inline-flex shrink-0 items-center gap-1.5 rounded-full bg-[#F2F2F7] px-3 py-1.5 text-xs font-medium text-[#1D1D1F] transition hover:bg-[#E5E5EA] dark:bg-[#2C2C2E] dark:text-[#F5F5F7] dark:hover:bg-[#3A3A3C]"
        >
          <Check v-if="copied" class="h-3.5 w-3.5 text-[#34C759] dark:text-[#30D158]" />
          <Copy v-else class="h-3.5 w-3.5 text-[#86868B]" />
          {{ copied ? (props.lang === 'ru' ? 'Скопировано' : 'Copied') : (props.lang === 'ru' ? 'Копировать' : 'Copy') }}
        </button>
      </div>

      <pre class="overflow-x-auto bg-[#FAFAFC] p-6 font-mono text-xs leading-relaxed text-[#1D1D1F] dark:bg-[#141416] dark:text-[#E5E5EA]"><code>{{ currentDoc.code }}</code></pre>
    </div>
  </section>
</template>
