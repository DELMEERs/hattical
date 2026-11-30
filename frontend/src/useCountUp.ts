import { onBeforeUnmount, ref, watch, type Ref } from 'vue'

export function motionPreference() {
  return window.matchMedia('(prefers-reduced-motion: reduce)')
}

export function duration(token: string) {
  return parseFloat(getComputedStyle(document.documentElement).getPropertyValue(token))
}

export function useCountUp(target: Readonly<Ref<number>>, milliseconds: number) {
  const value = ref(target.value)
  const preference = motionPreference()
  let frame = 0

  function update() {
    cancelAnimationFrame(frame)
    if (preference.matches || value.value === target.value) {
      value.value = target.value
      return
    }
    const from = value.value
    const start = performance.now()
    function tick(now: number) {
      const fraction = Math.min(1, (now - start) / milliseconds)
      value.value = Math.round(from + fraction * (target.value - from))
      if (fraction < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
  }
  watch(target, update, { flush: 'sync' })
  preference.addEventListener('change', update)
  onBeforeUnmount(() => {
    cancelAnimationFrame(frame)
    preference.removeEventListener('change', update)
  })
  return value
}
