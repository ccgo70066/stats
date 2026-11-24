<template>
    <!-- 设置主播对话框：权限项与业务系统的「主播权限」面板一致，一行一项 -->
    <el-drawer
        class="ag-operate-dialog"
        :close-on-click-modal="false"
        :model-value="manager.form.operate == 'set_anchor'"
        @close="manager.toggleForm"
        width="460px"
    >
        <template #header>
            <div class="title">{{ dialogTitle }}</div>
        </template>
        <div class="set-anchor-tip">
            <el-alert type="info" :closable="false" show-icon :title="dialogTip" />
        </div>
        <el-form label-width="110px" @submit.prevent="">
            <el-form-item :label="t('user.list.id')">
                <span>{{ row?.id }}</span>
            </el-form-item>
            <el-form-item :label="t('user.list.nickname')">
                <span>{{ row?.nickname }}</span>
            </el-form-item>

            <el-form-item v-for="item in powerItems" :key="item.key" :label="item.label">
                <!-- 开关项：是/否 或 关闭/开启，取值 1/0 -->
                <el-switch
                    v-if="item.toggle"
                    v-model="powers[item.key]"
                    :active-value="1"
                    :inactive-value="0"
                    :active-text="item.toggle.on"
                    :inactive-text="item.toggle.off"
                />
                <!-- 档位 / 出红项：下拉选择序号，清空即回落到未设置（0） -->
                <el-select
                    v-else-if="item.options"
                    :model-value="powers[item.key] || undefined"
                    :placeholder="t('common.pleaseSelect', { field: item.label })"
                    clearable
                    class="anchor-power-select"
                    @update:model-value="setLevel(item.key, $event)"
                >
                    <el-option v-for="option in item.options" :key="option.value" :value="option.value" :label="option.label" />
                </el-select>
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button v-blur @click="manager.toggleForm()">{{ t('common.cancel') }}</el-button>
            <el-button v-blur type="primary" :loading="submitting" @click="submit">{{ t('common.confirm') }}</el-button>
        </template>
    </el-drawer>
</template>

<script setup lang="ts">
import { setUserAnchor } from '@/api/admin/user'
import type { UserAnchorPowers } from '@/api/admin/user'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'

interface Props {
    manager: TableManagerInstance
}

const props = defineProps<Props>()
const emit = defineEmits<{ (e: 'refresh'): void }>()

const { t } = useI18n()
const submitting = ref(false)

// 被操作的用户行数据，由列表页在打开弹窗时写入表单扩展数据
const row = computed(() => props.manager.form.extend!['set_anchor'] as TableRow | undefined)

// 已是主播的用户再次打开只调整权限，标题与说明随之区分
const isAnchor = computed(() => row.value?.type == 2)
const dialogTitle = computed(() => (isAnchor.value ? t('user.list.anchorPowers') : t('user.list.setAnchor')))
const dialogTip = computed(() => (isAnchor.value ? t('user.list.anchorPowersTip') : t('user.list.setAnchorTip')))

// 权限项与后端 AnchorPowers 的字段一一对应，toggle 为开关列，options 为档位 / 出红列
type PowerKey = keyof UserAnchorPowers
interface PowerItem {
    key: PowerKey
    label: string
    toggle?: { on: string; off: string }
    options?: { value: number; label: string }[]
}

// 档位 1-5、出红 1-10，上限与后端 MaxTierLevel / MaxRedLevel 一致
const tierOptions = computed(() => Array.from({ length: 5 }, (_, index) => ({ value: index + 1, label: t(`user.list.tier${index + 1}`) })))
const redOptions = computed(() => Array.from({ length: 10 }, (_, index) => ({ value: index + 1, label: t(`user.list.red${index + 1}`) })))

const powerItems = computed<PowerItem[]>(() => [
    { key: 'base_box_power', label: t('user.list.powerBaseBox'), toggle: { on: t('user.list.optYes'), off: t('user.list.optNo') } },
    { key: 'box_play_level', label: t('user.list.powerBoxLevel'), options: tierOptions.value },
    { key: 'box_play_level2', label: t('user.list.powerBoxLevel2'), options: tierOptions.value },
    { key: 'box_play_level3', label: t('user.list.powerBoxLevel3'), options: tierOptions.value },
    { key: 'battle_power', label: t('user.list.powerBattle'), toggle: { on: t('user.list.optYes'), off: t('user.list.optNo') } },
    { key: 'battle_level', label: t('user.list.powerBattleLevel'), options: tierOptions.value },
    { key: 'battle_level2', label: t('user.list.powerBattleLevel2'), options: tierOptions.value },
    { key: 'battle_level3', label: t('user.list.powerBattleLevel3'), options: tierOptions.value },
    { key: 'box_bottom_power', label: t('user.list.powerBoxBottom'), toggle: { on: t('user.list.optOpen'), off: t('user.list.optClose') } },
    {
        key: 'battle_bottom_power',
        label: t('user.list.powerBattleBottom'),
        toggle: { on: t('user.list.optOpen'), off: t('user.list.optClose') },
    },
    { key: 'amount_level', label: t('user.list.powerRed'), options: redOptions.value },
    { key: 'roll_power', label: t('user.list.powerRoll'), toggle: { on: t('user.list.optYes'), off: t('user.list.optNo') } },
    { key: 'recovery_power', label: t('user.list.powerRecovery'), toggle: { on: t('user.list.optYes'), off: t('user.list.optNo') } },
])

// 默认值与后端 DefaultAnchorPowers 保持一致：开关全开（不走沉底与取回除外），档位与出红未设置
const defaultPowers = (): UserAnchorPowers => ({
    base_box_power: 1,
    box_play_level: 0,
    box_play_level2: 0,
    box_play_level3: 0,
    battle_power: 1,
    battle_level: 0,
    battle_level2: 0,
    battle_level3: 0,
    box_bottom_power: 0,
    battle_bottom_power: 0,
    amount_level: 0,
    roll_power: 1,
    recovery_power: 0,
})

const powers = reactive<UserAnchorPowers>(defaultPowers())

// 档位 / 出红下拉清空后为 undefined，统一回落为 0（未设置）
const setLevel = (key: PowerKey, value: number | undefined) => {
    powers[key] = value ?? 0
}

// 每次打开弹窗重新回显：优先取该行当前的列值，历史数据缺列时回落默认值
watch(
    () => props.manager.form.operate,
    (operate) => {
        if (operate != 'set_anchor') return

        const defaults = defaultPowers()
        const source = (row.value ?? {}) as Partial<UserAnchorPowers>
        for (const key of Object.keys(defaults) as PowerKey[]) {
            const value = source[key]
            powers[key] = typeof value == 'number' ? value : defaults[key]
        }

        // 普通用户设置为主播时取回功能强制关闭（不沿用历史列值）；已是主播调整权限时仍回显存值
        if (!isAnchor.value) powers.recovery_power = 0
    }
)

const submit = () => {
    if (!row.value) return

    submitting.value = true
    setUserAnchor(row.value!.id, { ...powers })
        .then(() => {
            props.manager.toggleForm()
            emit('refresh')
        })
        .finally(() => {
            submitting.value = false
        })
}
</script>

<style scoped lang="scss">
.set-anchor-tip {
    margin-bottom: 14px;
}

.anchor-power-select {
    width: 100%;
}
</style>
