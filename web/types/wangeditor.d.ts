// @wangeditor/editor-for-vue 的 package.json exports 未暴露类型，vue-tsc 无法解析，此处手动指向其 d.ts
declare module '@wangeditor/editor-for-vue' {
    import type { DefineComponent } from 'vue'

    export const Editor: DefineComponent<any, any, any>
    export const Toolbar: DefineComponent<any, any, any>
}
