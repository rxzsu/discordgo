<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { Check, Copy, ArrowUpRight, Sun, Moon } from 'lucide-vue-next'
import BenchmarkChart from './components/BenchmarkChart.vue'
import DocsSection from './components/DocsSection.vue'
import { bentoFeatures, type Lang } from './data/benchmarks'

const lang = ref<Lang>('ru')
const isDark = ref(false)
const copied = ref(false)

function applyTheme(dark: boolean) {
  document.documentElement.classList.toggle('dark', dark)
}

onMounted(() => {
  const saved = localStorage.getItem('theme')
  if (saved === 'dark' || saved === 'light') {
    isDark.value = saved === 'dark'
  } else {
    isDark.value = window.matchMedia('(prefers-color-scheme: dark)').matches
  }
  applyTheme(isDark.value)
})

watch(isDark, (val) => {
  applyTheme(val)
  localStorage.setItem('theme', val ? 'dark' : 'light')
})

async function copyInstall() {
  try {
    await navigator.clipboard.writeText('go get github.com/rxzsu/discordgo')
    copied.value = true
    setTimeout(() => (copied.value = false), 1600)
  } catch {
    // ignore clipboard errors
  }
}
</script>

<template>
  <div class="min-h-screen bg-[#F5F5F7] text-[#1D1D1F] transition-colors duration-300 dark:bg-black dark:text-[#F5F5F7]">
    <!-- Floating Pill Navbar -->
    <header class="sticky top-4 z-40 mx-auto max-w-3xl px-4">
      <div class="flex items-center justify-between rounded-full border border-black/[0.08] bg-white/75 px-4 py-2 shadow-[0_8px_30px_rgba(0,0,0,0.06)] backdrop-blur-xl transition-colors duration-300 dark:border-white/[0.12] dark:bg-[#1C1C1E]/75 dark:shadow-[0_8px_30px_rgba(0,0,0,0.45)]">
        <div class="flex items-center gap-2 pl-1">
          <span class="font-mono text-sm font-semibold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7]">
            rxzsu/discordgo
          </span>
          <span class="hidden rounded-full bg-black/[0.05] px-2 py-0.5 font-mono text-[11px] text-[#6E6E73] dark:bg-white/[0.1] dark:text-[#98989D] sm:inline-block">
            v1.10.1
          </span>
        </div>

        <div class="flex items-center gap-2">
          <a
            href="#docs"
            class="hidden rounded-full px-2.5 py-1 text-xs font-medium text-[#6E6E73] transition hover:text-[#1D1D1F] dark:text-[#98989D] dark:hover:text-white sm:inline-block"
          >
            {{ lang === 'ru' ? 'Доки' : 'Docs' }}
          </a>

          <!-- iOS Theme Toggle -->
          <button
            type="button"
            @click="isDark = !isDark"
            :aria-label="isDark ? 'Switch to light theme' : 'Switch to dark theme'"
            class="flex h-7 w-7 items-center justify-center rounded-full bg-[#E5E5EA] text-[#1D1D1F] transition hover:bg-[#D1D1D6] dark:bg-[#2C2C2E] dark:text-[#F5F5F7] dark:hover:bg-[#3A3A3C]"
          >
            <Sun v-if="isDark" class="h-3.5 w-3.5" />
            <Moon v-else class="h-3.5 w-3.5" />
          </button>

          <!-- iOS RU / EN Switch -->
          <div class="inline-flex rounded-full bg-[#E5E5EA] p-0.5 dark:bg-[#2C2C2E]">
            <button
              type="button"
              @click="lang = 'ru'"
              :class="[
                'rounded-full px-2.5 py-1 text-[11px] font-semibold transition-all',
                lang === 'ru'
                  ? 'bg-white text-[#1D1D1F] shadow-sm dark:bg-[#636366] dark:text-white'
                  : 'text-[#6E6E73] dark:text-[#98989D]',
              ]"
            >
              RU
            </button>
            <button
              type="button"
              @click="lang = 'en'"
              :class="[
                'rounded-full px-2.5 py-1 text-[11px] font-semibold transition-all',
                lang === 'en'
                  ? 'bg-white text-[#1D1D1F] shadow-sm dark:bg-[#636366] dark:text-white'
                  : 'text-[#6E6E73] dark:text-[#98989D]',
              ]"
            >
              EN
            </button>
          </div>

          <a
            href="https://github.com/rxzsu/discordgo"
            target="_blank"
            rel="noreferrer"
            class="inline-flex items-center gap-1 rounded-full bg-[#1D1D1F] px-3.5 py-1.5 text-xs font-medium text-white transition hover:bg-black dark:bg-[#F5F5F7] dark:text-[#1D1D1F] dark:hover:bg-white"
          >
            GitHub
            <ArrowUpRight class="h-3.5 w-3.5" />
          </a>
        </div>
      </div>
    </header>

    <main class="mx-auto max-w-4xl space-y-20 px-5 py-16 sm:py-24">
      <!-- Minimalist Hero -->
      <section class="text-center">
        <p class="mb-3 text-xs font-semibold uppercase tracking-widest text-[#0071E3] dark:text-[#0A84FF]">
          {{ lang === 'ru' ? 'Форк bwmarrin/discordgo · Go 1.27.4+' : 'Fork of bwmarrin/discordgo · Go 1.27.4+' }}
        </p>

        <h1 class="mx-auto max-w-2xl text-4xl font-bold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7] sm:text-5xl">
          {{
            lang === 'ru'
              ? 'Discord API на Go. Быстрее и без лишнего.'
              : 'Discord API for Go. Faster and cleaner.'
          }}
        </h1>

        <p class="mx-auto mt-4 max-w-xl text-base leading-relaxed text-[#6E6E73] dark:text-[#98989D]">
          {{
            lang === 'ru'
              ? 'Современный WebSocket, шардированный RateLimiter, встроенный ShardManager и исправленные утечки памяти.'
              : 'Modern WebSocket, 16-shard RateLimiter, built-in ShardManager, and fixed upstream memory leaks.'
          }}
        </p>

        <!-- Install Pill -->
        <div class="mt-7 flex justify-center">
          <button
            type="button"
            @click="copyInstall"
            class="inline-flex items-center gap-3 rounded-full border border-black/[0.08] bg-white px-5 py-2.5 font-mono text-xs text-[#1D1D1F] shadow-sm transition hover:shadow dark:border-white/[0.1] dark:bg-[#1C1C1E] dark:text-[#F5F5F7] md:text-sm"
          >
            <span class="text-[#0071E3] dark:text-[#0A84FF]">$</span>
            <span>go get github.com/rxzsu/discordgo</span>
            <Check v-if="copied" class="h-4 w-4 text-[#34C759] dark:text-[#30D158]" />
            <Copy v-else class="h-4 w-4 text-[#86868B] dark:text-[#8E8E93]" />
          </button>
        </div>

        <!-- 3 Clean KPI Tiles -->
        <div class="mt-12 grid gap-3 sm:grid-cols-3">
          <div class="rounded-3xl border border-black/[0.05] bg-white p-6 shadow-[0_2px_12px_rgba(0,0,0,0.03)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none">
            <div class="text-3xl font-bold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7]">4.39×</div>
            <div class="mt-1 text-xs font-medium text-[#6E6E73] dark:text-[#98989D]">
              {{ lang === 'ru' ? 'быстрее zlib-события' : 'faster zlib events' }}
            </div>
          </div>
          <div class="rounded-3xl border border-black/[0.05] bg-white p-6 shadow-[0_2px_12px_rgba(0,0,0,0.03)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none">
            <div class="text-3xl font-bold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7]">31×</div>
            <div class="mt-1 text-xs font-medium text-[#6E6E73] dark:text-[#98989D]">
              {{ lang === 'ru' ? 'меньше памяти на кадр' : 'less memory per frame' }}
            </div>
          </div>
          <div class="rounded-3xl border border-black/[0.05] bg-white p-6 shadow-[0_2px_12px_rgba(0,0,0,0.03)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none">
            <div class="text-3xl font-bold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7]">2.53×</div>
            <div class="mt-1 text-xs font-medium text-[#6E6E73] dark:text-[#98989D]">
              {{ lang === 'ru' ? 'быстрее REST-ответы' : 'faster REST responses' }}
            </div>
          </div>
        </div>
      </section>

      <!-- Benchmarks -->
      <BenchmarkChart :lang="lang" />

      <!-- Apple Bento Grid: Why Fork -->
      <section class="space-y-6">
        <div>
          <h2 class="text-2xl font-semibold tracking-tight text-[#1D1D1F] dark:text-[#F5F5F7] sm:text-3xl">
            {{ lang === 'ru' ? 'Отличия от bwmarrin' : 'What’s new vs bwmarrin' }}
          </h2>
          <p class="mt-1 text-sm text-[#6E6E73] dark:text-[#98989D]">
            {{ lang === 'ru' ? 'Главное, что изменилось в форке' : 'Key improvements over upstream' }}
          </p>
        </div>

        <div class="grid gap-3 sm:grid-cols-2">
          <div
            v-for="item in bentoFeatures"
            :key="item.title.en"
            class="rounded-3xl border border-black/[0.05] bg-white p-6 shadow-[0_2px_12px_rgba(0,0,0,0.03)] dark:border-white/[0.08] dark:bg-[#1C1C1E] dark:shadow-none"
          >
            <h3 class="text-base font-semibold text-[#1D1D1F] dark:text-[#F5F5F7]">{{ item.title[lang] }}</h3>
            <p class="mt-1.5 text-sm leading-relaxed text-[#6E6E73] dark:text-[#98989D]">{{ item.desc[lang] }}</p>
          </div>
        </div>
      </section>

      <!-- Docs -->
      <DocsSection :lang="lang" />
    </main>

    <footer class="border-t border-black/[0.06] py-8 text-center text-xs text-[#86868B] dark:border-white/[0.08] dark:text-[#8E8E93]">
      BSD-3-Clause ·
      <a href="https://github.com/rxzsu/discordgo" target="_blank" rel="noreferrer" class="text-[#1D1D1F] hover:underline dark:text-[#F5F5F7]">
        github.com/rxzsu/discordgo
      </a>
    </footer>
  </div>
</template>
