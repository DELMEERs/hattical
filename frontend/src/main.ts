import { createApp } from 'vue'
import '@fontsource/jetbrains-mono/latin-400.css'
import '@fontsource/jetbrains-mono/cyrillic-400.css'
import App from './App.vue'
import { loadLocalFonts } from './fonts'
import './style.css'
import './motion.css'

void loadLocalFonts().then(() => createApp(App).mount('#app'))
