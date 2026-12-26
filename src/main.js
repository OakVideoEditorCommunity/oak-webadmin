import { initLanguage } from './i18n.js'
import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './styles.css'

initLanguage()
createApp(App).use(router).mount('#app')
