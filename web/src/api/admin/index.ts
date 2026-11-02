import type { ClickRequest } from '@/components/clickCaptcha/index'
import request from '@/utils/request'

/**
 * 管理员登录请求参数
 */
export interface AdminLoginParams {
    username: string
    password: string
    remember: boolean
    code?: string
    captcha?: ClickRequest
}

/**
 * 管理员登录请求
 */
export function login(data: AdminLoginParams) {
    return request({
        url: '/admin/login',
        method: 'POST',
        data,
    })
}

/**
 * 首次绑定 Google 验证器确认请求参数
 */
export interface LoginConfirmParams {
    ticket: string
    code: string
}

/**
 * 首次绑定 Google 验证器确认请求：扫码后提交动态码完成绑定并换取登录令牌
 */
export function loginConfirm(data: LoginConfirmParams) {
    return request({
        url: '/admin/login-confirm',
        method: 'POST',
        data,
    })
}

/**
 * 重置指定管理员的 Google 验证器绑定（仅超级管理员可用）
 */
export function resetAdmin2fa(id: number | string) {
    return request(
        {
            url: `/admin/auth/admin/reset_2fa/${id}`,
            method: 'POST',
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 管理员注销请求
 */
export function logout() {
    return request({
        url: '/admin/logout',
        method: 'POST',
    })
}

/**
 * 获取管理员登录配置
 */
export function getLoginConfig() {
    return request({
        url: '/admin/login-config',
        method: 'GET',
    })
}

/**
 * 后台初始化请求
 */
export function getInit() {
    return request(
        {
            url: '/admin/init',
            method: 'GET',
        },
        {
            convertCase: true,
        }
    )
}

/**
 * 缓存清理接口
 */
export function clearCache(type: string) {
    return request(
        {
            url: '/admin/clear-cache',
            method: 'POST',
            data: { type },
        },
        {
            showSuccessMessage: true,
        }
    )
}

/**
 * 获取 AI 配置
 */
export function getAIConfig() {
    return request({
        url: '/admin/ai-config',
        method: 'GET',
    })
}
