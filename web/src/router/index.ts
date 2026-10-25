import staticRoutes from '@/router/static'
import { useConfig } from '@/stores/config'
import { menuTitle } from '@/utils/menuTitle'
import { loading } from '@/utils/loading'
import { useTitle } from '@vueuse/core'
import NProgress from 'nprogress'
import 'nprogress/nprogress.css'
import { createRouter, createWebHashHistory } from 'vue-router'

const router = createRouter({
    history: createWebHashHistory(),
    routes: staticRoutes,
})

// 路由加载前
router.beforeEach(() => {
    NProgress.configure({ showSpinner: false })
    NProgress.start()

    if (!window.loading) {
        loading.show()
        window.loading = true
    }
})

// 路由加载后
router.afterEach((to) => {
    if (window.loading) {
        loading.hide()
    }
    NProgress.done()

    // 设置浏览器标题（多语言菜单标题随当前语言实时取值）
    const config = useConfig()
    const title = menuTitle(to?.meta)
    useTitle().value = title ? `${title}${config.site.name ? ' - ' + config.site.name : ''}` : `${config.site.name}`
})

export default router
