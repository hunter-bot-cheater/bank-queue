<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { FormInstance, FormRules } from 'element-plus'
import AuthCard from '@/components/AuthCard.vue'
import { useUserStore } from '@/store/modules/user'

const router = useRouter()
const user = useUserStore()

// 角色选项与说明集中在一处。
// needCode 决定是否显示邀请口令输入框，普通客户不需要口令。
const roles = [
  { value: 'normal', label: '普通客户', desc: '可以取号、查看排队进度，注册后立即可用', needCode: false },
  { value: 'vip', label: 'VIP 客户', desc: '取号后有一次优先插队机会，需要 VIP 邀请口令', needCode: true },
  { value: 'teller', label: '柜员', desc: '在叫号台叫号与办理业务，需要柜员邀请口令', needCode: true },
  { value: 'admin', label: '管理员', desc: '管理用户、窗口与号票，需要管理员邀请口令', needCode: true },
]

// 表单用一个 reactive 对象承载，字段与请求体一一对应，提交时不用二次拼装。
// confirm 只做前端一致性校验，不会发给后端；inviteCode 只有特殊角色才提交非空值。
const formRef = ref<FormInstance>()
const form = reactive({ username: '', password: '', confirm: '', role: 'normal', inviteCode: '' })
const loading = ref(false)

// 当前选中角色，用于动态渲染说明与口令字段。
// roles 里的顺序就是下拉框顺序，找不到时退回第一项，避免出现空白说明条。
const currentRole = computed(() => {
  for (const item of roles) {
    if (item.value === form.role) {
      return item
    }
  }
  return roles[0]
})

// needCode 同时控制字段显隐与校验分支。
// 三个特殊角色共用同一个输入框，口令由后端按角色取对应的配置项比对。
const needCode = computed(() => currentRole.value.needCode)

// 确认密码必须和第一次输入一致，服务端只校验长度与格式。
// 前端多这一层是为了在提交前给出即时反馈，减少一次往返。
const validateConfirm = (_rule: unknown, value: string, callback: (error?: Error) => void) => {
  if (value !== form.password) {
    callback(new Error('两次输入的密码不一致'))
    return
  }
  callback()
}

// 口令只在特殊角色下必填，切回普通客户时校验自动跳过。
// 这里只判断非空，长度与正确性由后端校验，前端不复制一份口令规则。
const validateCode = (_rule: unknown, value: string, callback: (error?: Error) => void) => {
  if (needCode.value && value.trim() === '') {
    callback(new Error('请输入该角色的邀请口令'))
    return
  }
  callback()
}

// 前端规则只做格式与必填检查，目的是少发一次必然失败的请求。
// 用户名是否重复、口令是否匹配仍以后端为准。
const rules: FormRules = {
  username: [
    { required: true, message: '请输入用户名', trigger: 'blur' },
    { pattern: /^[A-Za-z0-9_]{3,32}$/, message: '3 到 32 位字母、数字或下划线', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入密码', trigger: 'blur' },
    { min: 8, max: 72, message: '密码长度 8 到 72 位', trigger: 'blur' },
  ],
  confirm: [{ required: true, validator: validateConfirm, trigger: 'blur' }],
  inviteCode: [{ validator: validateCode, trigger: 'blur' }],
}

// changeRole 切换角色时清掉上一位角色的口令，避免误提交。
// changeRole 在切换角色时清空口令输入。
// 不清的话上一位角色的口令会留在框里，提交时容易被误带到新角色。
function changeRole(): void {
  form.inviteCode = ''
}

// homeOf 决定注册成功后落在哪个页面。
// 柜员与管理员不进大厅取号，直接去各自的工作台。
function homeOf(role: string): string {
  if (role === 'admin') {
    return '/admin'
  }
  if (role === 'teller') {
    return '/teller'
  }
  return '/'
}

// submit 先跑表单校验，再调注册接口。
// 注册成功即视为登录，直接按返回的角色决定落点，不再让用户手动登录一次。
async function submit(): Promise<void> {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    return
  }
  loading.value = true
  try {
    const resp = await user.register({
      username: form.username,
      password: form.password,
      role: form.role,
      invite_code: form.inviteCode.trim(),
    })
    ElMessage.success('注册成功，已自动登录')
    void router.replace(homeOf(resp.user.role))
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthCard title="创建账号" subtitle="游客可以直接查看排队状态，取号才需要账号">
    <el-form
      ref="formRef"
      :model="form"
      :rules="rules"
      label-position="top"
      class="auth-form"
      @submit.prevent="submit"
    >
      <el-form-item label="用户名" prop="username">
        <el-input
          v-model="form.username"
          size="large"
          autocomplete="username"
          placeholder="3 到 32 位字母、数字或下划线"
        />
      </el-form-item>

      <div class="form-row">
        <el-form-item label="密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            size="large"
            autocomplete="new-password"
            show-password
            placeholder="至少 8 位"
          />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirm">
          <el-input
            v-model="form.confirm"
            type="password"
            size="large"
            autocomplete="new-password"
            show-password
            placeholder="再输入一次"
          />
        </el-form-item>
      </div>

      <el-form-item label="账号类型" prop="role">
        <el-select v-model="form.role" size="large" class="role-select" @change="changeRole">
          <el-option v-for="item in roles" :key="item.value" :label="item.label" :value="item.value" />
        </el-select>
      </el-form-item>

      <div class="role-hint">{{ currentRole.desc }}</div>

      <el-form-item v-if="needCode" label="邀请口令" prop="inviteCode">
        <el-input
          v-model="form.inviteCode"
          size="large"
          autocomplete="off"
          placeholder="向部署者索取该角色的口令"
        />
      </el-form-item>

      <el-button type="primary" size="large" round class="submit" native-type="submit" :loading="loading">
        注册并登录
      </el-button>
    </el-form>

    <template #foot>
      已有账号？<router-link to="/login" class="link">去登录</router-link>
    </template>
  </AuthCard>
</template>

<style scoped>
.auth-form {
  margin-top: 22px;
}

/* 两列密码框在窄屏下退成单列，避免输入框过窄 */
.form-row {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.role-select {
  width: 100%;
}

.role-hint {
  margin: -8px 0 14px;
  padding: 10px 12px;
  border-radius: var(--qb-radius-sm);
  background: rgba(0, 0, 0, 0.035);
  font-size: 12px;
  line-height: 1.5;
  color: var(--qb-text-secondary);
}

.submit {
  width: 100%;
  margin-top: 6px;
  height: 44px;
  font-size: 14px;
}

.link {
  color: var(--qb-blue);
  text-decoration: none;
}

.link:hover {
  text-decoration: underline;
}

:deep(.el-form-item__label) {
  font-size: 12.5px;
  color: var(--qb-text-secondary);
  padding-bottom: 4px;
}

:deep(.el-form-item) {
  margin-bottom: 16px;
}

@media (max-width: 480px) {
  .form-row {
    grid-template-columns: 1fr;
    gap: 0;
  }
}
</style>
