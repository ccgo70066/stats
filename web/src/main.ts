import App from '@/App.vue'
import { registerIcons } from '@/components/icon/index.js'
import { setupI18n } from '@/lang/index'
import router from '@/router/index'
import pinia from '@/stores/index'
import { registerDirectives } from '@/utils/directive'
import elementPlus, { ElTooltip } from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/display.css'
import mitt from 'mitt'
import { createApp } from 'vue'
import '@/styles/index.scss'

async function start() {
    const app = createApp(App)

    // element plus 未提供 ConfigProvider 级别的 tooltip 延时配置，此处覆盖 ElTooltip 组件的默认 props，
    // 使全站 tooltip（含表格 showOverflowTooltip、组件内部使用的 tooltip）统一生效
    const tooltipProps = ElTooltip.props as unknown as Record<string, { default: number }>
    tooltipProps.showAfter.default = 800 // 鼠标移入显示延时，单位 ms
    tooltipProps.hideAfter.default = 200 // 隐藏延时，单位 ms

    // showAfter 对 hover / click / contextmenu 等触发方式一视同仁，会导致 el-popconfirm、
    // trigger="click" 的 el-popover / el-dropdown 等点击弹出的浮层也被延迟。
    // 这里包装 ElTooltip.setup：当触发方式包含 click / contextmenu 时把 showAfter 视为 0（点击不延时），
    // 其余（hover）保持上面设置的默认延时。因所有内部组件复用同一个 ElTooltip 对象，一处生效即可全站覆盖。
    const rawTooltipSetup = (ElTooltip as unknown as { setup?: (...args: any[]) => any }).setup
    if (rawTooltipSetup) {
        ;(ElTooltip as any).setup = (props: any, ctx: any) => {
            const isPressTrigger = () => {
                const trigger = props.trigger
                const list = Array.isArray(trigger) ? trigger : [trigger]
                return list.includes('click') || list.includes('contextmenu')
            }
            const patchedProps = new Proxy(props, {
                get(target, key) {
                    // 仅在读取 showAfter 且为点击类触发时返回 0，其余属性透传（保持响应式追踪）
                    if (key === 'showAfter' && isPressTrigger()) return 0
                    return Reflect.get(target, key)
                },
            })
            return rawTooltipSetup(patchedProps, ctx)
        }
    }

    app.use(pinia)
    app.use(router)
    app.use(elementPlus)

    await setupI18n(app)

    // 全局注册
    registerIcons(app) // icon
    registerDirectives(app) // 指令

    app.mount('#app')

    // 将 mitt 事件总线挂载到 vue 全局属性
    app.config.globalProperties.eventBus = mitt()
}

start()
