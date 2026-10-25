import i18n, { type LangKey } from '@/lang/index'
import { useConfig } from '@/stores/config'
import { camelCase } from 'lodash-es'
import type { RouteRecordRaw } from 'vue-router'

const pickTitleLang = (titleLang: Record<string, string>, lang: string): string => {
    return titleLang[lang] ?? titleLang[camelCase(lang)] ?? ''
}

/**
 * 获取菜单标题的多语言文本
 * 优先返回当前语言的译文（meta.titleLang），未命中则回退基础标题（meta.title，若为 i18n key 则尝试翻译）
 *
 * 独立成模块以避免与 utils/router、router/index 之间的循环依赖
 * @param meta 路由 / 菜单的 meta 数据
 */
export const menuTitle = (meta?: RouteRecordRaw['meta']): string => {
    if (!meta) return ''

    const config = useConfig()
    const titleLang = meta.titleLang as Record<string, string> | undefined
    const lang = config.lang.active as LangKey
    if (titleLang && typeof titleLang === 'object') {
        const translated = pickTitleLang(titleLang, lang)
        if (translated) {
            return translated
        }
    }

    const title = meta.title as string | undefined
    if (title && i18n.global.te(title)) {
        return i18n.global.t(title)
    }
    return title ?? ''
}
