import { createApp } from 'vue'
import { ElAlert, ElAvatar, ElButton, ElDialog, ElEmpty, ElForm, ElFormItem, ElInput, ElInputNumber, ElLoadingDirective, ElOption, ElPagination, ElSelect, ElSwitch, ElTable, ElTableColumn, ElTag, ElTimePicker } from 'element-plus'
import 'element-plus/dist/index.css'
import App from './App.vue'
import router from './router.js'
import './style.css'

const app = createApp(App)
app.directive('loading', ElLoadingDirective)
for (const component of [ElAlert, ElAvatar, ElButton, ElDialog, ElEmpty, ElForm, ElFormItem, ElInput, ElInputNumber, ElOption, ElPagination, ElSelect, ElSwitch, ElTable, ElTableColumn, ElTag, ElTimePicker]) app.use(component)
app.use(router).mount('#app')
