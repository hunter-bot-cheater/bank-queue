import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import { ArrowDown } from '@element-plus/icons-vue'

import App from './App.vue'
import router from './router'
import './styles.css'

// 应用装配顺序：图标、Pinia、路由、Element Plus，最后挂载。
// Pinia 必须在路由之前注册，否则守卫里读 store 会拿不到实例。
const app = createApp(App)

// 图标按需注册。全量注册会把整套图标打进包里，多出几百 KB，
// 新增图标时在这里补一行，用到未注册的图标会在模板里直接报错，容易发现。
app.component('ArrowDown', ArrowDown)

app.use(createPinia())
app.use(router)
app.use(ElementPlus)
app.mount('#app')
