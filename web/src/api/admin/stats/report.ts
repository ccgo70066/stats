import { adminBaseRoutePath } from '@/router/static/adminBase'
import { useAdminInfo } from '@/stores/adminInfo'
import { useConfig } from '@/stores/config'
import { getBaseURL } from '@/utils/request'
import axios from 'axios'
import { ElMessage } from 'element-plus'

/**
 * 报表 CSV 导出：走裸 axios 而非全局 request 实例
 * 全局响应拦截器强制校验 response.data.code===0，blob 响应无法通过该校验，故在此自行处理
 * 失败时后端返回 JSON 错误体（blob 形式），解析后提示；成功时取 Content-Disposition 文件名触发下载
 */
export async function exportReportCSV(url: string, data: AnyObj, fallbackName: string) {
    const adminInfo = useAdminInfo()
    let finalUrl = url
    if (adminBaseRoutePath !== '/admin' && /^\/admin\//.test(finalUrl)) {
        finalUrl = finalUrl.replace(/^\/admin\//, adminBaseRoutePath + '/')
    }
    const resp = await axios({
        url: finalUrl,
        baseURL: getBaseURL(),
        method: 'POST',
        data,
        responseType: 'blob',
        headers: {
            Authorization: `Bearer ${adminInfo.token}`,
            lang: useConfig().lang.active,
        },
    })

    if (resp.data.type && String(resp.data.type).includes('json')) {
        let message = ''
        try {
            message = JSON.parse(await resp.data.text())?.message ?? ''
        } catch {
            // 非 JSON 内容按空消息处理
        }
        ElMessage.error(message || 'Export failed')
        return false
    }

    const disposition = resp.headers['content-disposition'] ?? ''
    const matched = /filename="?([^";]+)"?/.exec(disposition)
    const a = document.createElement('a')
    a.href = URL.createObjectURL(resp.data)
    a.download = matched?.[1] || `${fallbackName}.csv`
    a.click()
    URL.revokeObjectURL(a.href)
    return true
}

/**
 * 按表格管理器的当前筛选条件组装导出请求体（公共搜索 + 快速搜索 + 排序，limit=0 表示后端不分页全量导出）
 */
export function buildReportExportBody(manager: any) {
    const wheres: AnyObj[] = []
    const com = manager.getComSearchData()
    if (com !== false) wheres.push(com)
    const keywords = manager.table.filter?.quickSearchKeywords
    if (keywords) {
        const quick = manager.getQuickSearchData(keywords)
        if (quick !== false) wheres.push(quick)
    }
    return {
        wheres,
        page: 1,
        limit: 0,
        sort: manager.table.filter?.sort,
        order: manager.table.filter?.order,
    }
}
