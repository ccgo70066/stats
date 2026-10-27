<!-- wangEditor 5 富文本编辑器实现，由 editor.vue 容器自动加载 -->
<template>
    <div class="ag-wang-editor w100">
        <Toolbar :editor="editorRef" :defaultConfig="toolbarConfig" class="ag-wang-editor-toolbar" mode="default" />
        <div class="ag-wang-editor-content">
            <Editor :defaultConfig="editorConfig" :modelValue="modelValue" mode="default" @onCreated="handleCreated" @onChange="handleChange" />
        </div>
        <!-- 查看源码弹窗 -->
        <el-dialog v-model="sourceVisible" title="查看源码" width="640px" append-to-body :close-on-click-modal="false">
            <el-input v-model="sourceHtml" type="textarea" :rows="16" resize="none" class="ag-wang-editor-source-textarea" />
            <template #footer>
                <el-button @click="sourceVisible = false">取消</el-button>
                <el-button type="primary" @click="handleSourceConfirm">确定</el-button>
            </template>
        </el-dialog>
    </div>
</template>

<script lang="ts">
import { Boot } from '@wangeditor/editor'
import type { IDomEditor, IButtonMenu } from '@wangeditor/editor'

// 编辑器实例 -> 查看源码回调。使用全局注册表，以兼容多编辑器实例共存
// 以及热更新导致本模块重新求值时，已注册菜单仍能查找到回调
type SourceCodeHandler = (editor: IDomEditor) => void
interface SourceCodeRegistry {
    handlers: Map<IDomEditor, SourceCodeHandler>
    registered: boolean
}
const globalScope = globalThis as typeof globalThis & { __agWangEditorSourceCode?: SourceCodeRegistry }
if (globalScope.__agWangEditorSourceCode == null) {
    globalScope.__agWangEditorSourceCode = { handlers: new Map(), registered: false }
}
const sourceCodeRegistry = globalScope.__agWangEditorSourceCode

// 自定义“查看源码”工具栏按钮，exec 时回调组件侧逻辑打开弹窗
class SourceCodeMenu implements IButtonMenu {
    readonly title = '查看源码'
    readonly iconSvg =
        '<svg viewBox="0 0 1024 1024"><path d="M320 96L64 512l256 416 64-68-192-348 192-348zM704 96l-64 68 192 348-192 348 64 68 256-416z"/></svg>'
    readonly tag = 'button'
    readonly alwaysEnable = true
    getValue(): string | boolean {
        return ''
    }
    isActive(): boolean {
        return false
    }
    isDisabled(): boolean {
        return false
    }
    exec(editor: IDomEditor): void {
        sourceCodeRegistry.handlers.get(editor)?.(editor)
    }
}

// 菜单 key 必须全局唯一，只注册一次
if (!sourceCodeRegistry.registered) {
    sourceCodeRegistry.registered = true
    Boot.registerMenu({ key: 'sourceCode', factory: () => new SourceCodeMenu() })
}
</script>

<script setup lang="ts">
import '@wangeditor/editor/dist/css/style.css'
import { Editor, Toolbar } from '@wangeditor/editor-for-vue'
import type { IEditorConfig, IToolbarConfig } from '@wangeditor/editor'
import { onBeforeUnmount, ref, shallowRef } from 'vue'
import { upload } from '@/api/common'

interface Props {
    // 富文本内容（由 editor.vue 容器传入）
    modelValue?: string
    // 占位提示
    placeholder?: string
}

const props = withDefaults(defineProps<Props>(), {
    modelValue: '',
    placeholder: '',
})

const emit = defineEmits<{
    (e: 'update:modelValue', value: string): void
}>()

// 编辑器实例，必须用 shallowRef
const editorRef = shallowRef<IDomEditor>()

const toolbarConfig: Partial<IToolbarConfig> = {
    // 在工具栏首位插入自定义“查看源码”按钮
    insertKeys: { index: 0, keys: ['sourceCode'] },
    excludeKeys: [
        'group-video', // 视频
        'fullScreen', // 全屏
        'code-block', // 代码块
        'insertImage', // 网络图片（保留上传图片）
    ],
}

const editorConfig: Partial<IEditorConfig> = {
    placeholder: props.placeholder,
    MENU_CONF: {
        uploadImage: {
            // 使用项目通用的 /common/upload 上传接口
            async customUpload(file: File, insertFn: (url: string, alt: string, href: string) => void) {
                const res = await upload({ file, topic: 'editor' })
                const url = res.data?.data?.url ?? ''
                if (url) insertFn(url, file.name, url)
            },
        },
    },
}

// —— 查看源码 ——
const sourceVisible = ref(false)
const sourceHtml = ref('')
// 当前正在编辑源码的编辑器实例
let sourceEditor: IDomEditor | null = null

const openSourceDialog = (editor: IDomEditor) => {
    sourceEditor = editor
    sourceHtml.value = editor.getHtml()
    sourceVisible.value = true
}

const handleSourceConfirm = () => {
    // 内容为空时回退为空段落，避免 setHtml('') 异常写回
    const html = sourceHtml.value.trim() === '' ? '<p><br></p>' : sourceHtml.value
    sourceEditor?.setHtml(html)
    sourceVisible.value = false
}

const handleCreated = (editor: IDomEditor) => {
    editorRef.value = editor
    // 注册该编辑器实例的查看源码回调
    sourceCodeRegistry.handlers.set(editor, openSourceDialog)
}

const handleChange = (editor: IDomEditor) => {
    emit('update:modelValue', editor.getHtml())
}

// 组件销毁时，及时销毁编辑器，防止内存泄漏
onBeforeUnmount(() => {
    const editor = editorRef.value
    if (editor == null) return
    sourceCodeRegistry.handlers.delete(editor)
    editor.destroy()
})
</script>

<style scoped lang="scss">
.ag-wang-editor {
    border: 1px solid var(--el-border-color);
    z-index: 100;

    .ag-wang-editor-toolbar {
        border-bottom: 1px solid var(--el-border-color);
    }

    .ag-wang-editor-content {
        // Editor 组件根节点内联 height:100%，必须有确定高度的父容器，否则塌陷
        height: 320px;
        overflow-y: auto;
    }
}

// 查看源码弹窗的 textarea 使用等宽字体
.ag-wang-editor-source-textarea {
    :deep(.el-textarea__inner) {
        font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
        font-size: 12px;
    }
}
</style>
