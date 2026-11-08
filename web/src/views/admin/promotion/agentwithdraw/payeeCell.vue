<template>
    <div class="payee-cell">
        <!-- 银行卡：收款人 + 银行名称 + 收款账号 -->
        <template v-if="row.type == 'bank'">
            <div class="main">{{ row.payee_name || '-' }}</div>
            <div class="sub">{{ [row.bank_name, row.account].filter(Boolean).join(' · ') }}</div>
        </template>
        <!-- 钱包：交易地址 + 币种 -->
        <template v-else-if="row.type == 'wallet'">
            <div class="main">{{ row.address || '-' }}</div>
            <div class="sub">{{ row.currency || '' }}</div>
        </template>
        <!-- 平台币：到账用户昵称 + 用户 ID -->
        <template v-else-if="row.type == 'coin'">
            <div class="main">{{ row.user_nickname || '-' }}</div>
            <div class="sub">UID: {{ row.user_id }}</div>
        </template>
        <span v-else>-</span>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

// 由表格的 customRender 渲染器注入（见 cellRenderer/customRender.vue），此处只关心行数据
const props = defineProps<{ renderRow?: TableRow }>()

const row = computed(() => props.renderRow ?? {})
</script>

<style scoped lang="scss">
.payee-cell {
    line-height: 1.4;

    .main {
        word-break: break-all;
    }

    .sub {
        font-size: 12px;
        color: var(--el-text-color-secondary);
        word-break: break-all;
    }
}
</style>
