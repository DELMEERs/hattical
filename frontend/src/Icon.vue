<script setup lang="ts">
const props = defineProps<{ name: string }>()
const icons = import.meta.glob('./art/*.svg', { eager: true, query: '?url', import: 'default' }) as Record<string, string>
</script>

<template>
  <img v-if="icons[`./art/${props.name}.svg`]" :src="icons[`./art/${props.name}.svg`]" class="icon" alt="" draggable="false">
</template>
