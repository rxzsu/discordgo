<script setup lang="ts">
import { ref } from 'vue'
import { benchmarkData, type BenchmarkRow, type Lang } from '../data/benchmarks'

const props = defineProps<{ lang: Lang }>()
const metric = ref<'speed' | 'memory'>('speed')

function forkVal(row: BenchmarkRow): number {
  return metric.value === 'speed' ? row.forkNs : row.forkBytes
}

function upVal(row: BenchmarkRow): number {
  return metric.value === 'speed' ? row.upstreamNs : row.upstreamBytes
}

function formatVal(val: number): string {
  if (metric.value === 'speed') {
    return `${val.toLocaleString('en-US', { maximumFractionDigits: 1 })} ns`
  }
  return `${val.toLocaleString('en-US')} B`
}

function barPct(val: number, row: BenchmarkRow): string {
  const max = Math.max(forkVal(row), upVal(row))
  if (max === 0) return '0%'
  return `${Math.max((val / max) * 100, 5)}%`
}
</script>

<template>
  <section id="benchmarks" class="space-y-6">
    <div class="flex flex-col justify-between gap-4 sm:flex-row sm:items-end">
      <div>
        <h2 class="text-2xl font-semibold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7] sm:text-3xl">
          {{ props.lang === 'ru' ? 'Быстрее в цифрах' : 'Faster by the numbers' }}
        </h2>
        <p class="mt-1 text-sm text-[#6E6E73] dark:text-[#98989D]">
          {{
            props.lang === 'ru'
              ? 'Одинаковые тесты на Ryzen 5 5600X · чем меньше, тем лучше'
              : 'Identical benchmarks on Ryzen 5 5600X · lower is better'
          }}
        </p>
      </div>

      <!-- iOS Segmented Control -->
      <div class="inline-flex rounded-full bg-[#E5E5EA]/80 p-1 dark:bg-[#2C2C2E]">
        <button
          type="button"
          @click="metric = 'speed'"
          :class="[
            'rounded-full px-4 py-1.5 text-xs font-medium transition-all',
            metric === 'speed'
              ? 'bg-white text-[#1D1D1F] shadow-sm dark:bg-[#636366] dark:text-white'
              : 'text-[#6E6E73] hover:text-[#1D1D1F] dark:text-[#98989D] dark:hover:text-white',
          ]"
        >
          {{ props.lang === 'ru' ? 'Скорость (ns)' : 'Speed (ns)' }}
        </button>
        <button
          type="button"
          @click="metric = 'memory'"
          :class="[
            'rounded-full px-4 py-1.5 text-xs font-medium transition-all',
            metric === 'memory'
              ? 'bg-white text-[#1D1D1F] shadow-sm dark:bg-[#636366] dark:text-white'
              : 'text-[#6E6E73] hover:text-[#1D1D1F] dark:text-[#98989D] dark:hover:text-white',
          ]"
        >
          {{ props.lang === 'ru' ? 'Память (B)' : 'Memory (B)' }}
        </button>
      </div>
    </div>

    <!-- Clean Apple Cards -->
    <div class="space-y-3">
      <div
        v-for="row in benchmarkData"
        :key="row.id"
        class="rounded-3xl border border-black/[0.05] bg-white p-5 shadow-[0_2px_12px_rgba(0,0,0,0.03)] transition hover:shadow-[0_6px_20px_rgba(0,0,0,0.06)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none dark:hover:border-white/[0.14]"
      >
        <div class="mb-3.5 flex flex-wrap items-center justify-between gap-2">
          <div>
            <span class="text-sm font-semibold text-[#1D1D1F] dark:text-[#F5F5F7]">{{ row.label[props.lang] }}</span>
            <span class="ml-2 font-mono text-xs text-[#86868B] dark:text-[#8E8E93]">{{ row.name }}</span>
          </div>
          <span class="rounded-full bg-[#34C759]/12 px-3 py-0.5 text-xs font-semibold text-[#1E8E3E] dark:bg-[#30D158]/15 dark:text-[#30D158]">
            {{ metric === 'speed' ? row.speedBadge[props.lang] : row.memBadge[props.lang] }}
          </span>
        </div>

        <div class="space-y-2">
          <!-- Fork -->
          <div class="flex items-center gap-3">
            <span class="w-20 shrink-0 text-xs font-medium text-[#0071E3] dark:text-[#0A84FF]">rxzsu</span>
            <div class="h-2.5 flex-1 overflow-hidden rounded-full bg-[#F2F2F7] dark:bg-[#2C2C2E]">
              <div
                class="h-full rounded-full bg-[#0071E3] transition-all duration-500 dark:bg-[#0A84FF]"
                :style="{ width: barPct(forkVal(row), row) }"
              />
            </div>
            <span class="w-20 shrink-0 text-right font-mono text-xs font-semibold text-[#1D1D1F] dark:text-[#F5F5F7]">
              {{ formatVal(forkVal(row)) }}
            </span>
          </div>

          <!-- Upstream -->
          <div class="flex items-center gap-3">
            <span class="w-20 shrink-0 text-xs text-[#86868B] dark:text-[#8E8E93]">bwmarrin</span>
            <div class="h-2.5 flex-1 overflow-hidden rounded-full bg-[#F2F2F7] dark:bg-[#2C2C2E]">
              <div
                class="h-full rounded-full bg-[#D1D1D6] transition-all duration-500 dark:bg-[#48484A]"
                :style="{ width: barPct(upVal(row), row) }"
              />
            </div>
            <span class="w-20 shrink-0 text-right font-mono text-xs text-[#86868B] dark:text-[#8E8E93]">
              {{ formatVal(upVal(row)) }}
            </span>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
