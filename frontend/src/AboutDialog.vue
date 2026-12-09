<script setup lang="ts">
import { onMounted, useTemplateRef } from 'vue'
import projectLicense from '../../LICENSE?raw'
import wailsLicense from '../../licenses/Wails-MIT.txt?raw'

defineEmits<{ close: [] }>()
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const licenses = [
  {
    name: 'Solar Icons',
    credit: '480 Design. Иконки экспортированы из макета и адаптированы для интерфейса.',
    source: 'https://www.figma.com/community/file/1166831539721848736',
    license: 'CC BY 4.0',
    licenseUrl: 'https://creativecommons.org/licenses/by/4.0/',
  },
  {
    name: 'Wails',
    credit: 'Lea Anthony. Фреймворк настольного приложения.',
    source: 'https://wails.io/',
    license: 'MIT',
    licenseText: wailsLicense,
  },
]

function openExternal(event: MouseEvent) {
  const runtime = (window as Window & { runtime?: { BrowserOpenURL(url: string): void } }).runtime
  if (!runtime || !(event.currentTarget instanceof HTMLAnchorElement)) return
  event.preventDefault()
  runtime.BrowserOpenURL(event.currentTarget.href)
}

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <Teleport to="body">
    <dialog ref="dialog" class="about-dialog" aria-labelledby="about-title" @close="$emit('close')">
      <h2 id="about-title">О программе</h2>
      <p>hattical · только для Linux</p>
      <details><summary>Лицензия hattical — MIT</summary><pre>{{ projectLicense }}</pre></details>
      <h3 class="license-list">Сторонние материалы</h3>
      <ul>
        <li v-for="item in licenses" :key="item.name">
          <a :href="item.source" target="_blank" rel="noopener noreferrer" @click="openExternal">{{ item.name }}</a>
          <p>{{ item.credit }}</p>
          <a v-if="item.licenseUrl" :href="item.licenseUrl" target="_blank" rel="noopener noreferrer" @click="openExternal">{{ item.license }}</a>
          <details v-else><summary>{{ item.license }}</summary><pre>{{ item.licenseText }}</pre></details>
        </li>
      </ul>
      <form method="dialog" class="dialog-actions"><button class="button" autofocus>закрыть</button></form>
    </dialog>
  </Teleport>
</template>
