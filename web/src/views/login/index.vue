<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, type FormInstance, type FormRules } from 'element-plus'
import AuthCard from '@/components/AuthCard.vue'
import { useUserStore } from '@/store/modules/user'
import { claimAccount, pickFreeAccount, releaseAccount } from '@/utils/auth'

const router = useRouter()
const route = useRoute()
const user = useUserStore()

// 登录表单只收账号密码，角色由后端按用户名查库决定。
// 前端不提供角色选择，避免用户误以为选哪个角色就能以哪个身份登录。
const formRef = ref<FormInstance>()
const form = reactive({ username: '', password: '' })
// 只做必填校验，密码长度与格式由后端判定。
// 前端不复制密码规则，改规则时只需改一处。
const rules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}
const loading = ref(false)

// 演示账号只在开发环境出现，方便本地按角色开多个标签页联调。
// 四个角色各给一组账号，点一下自动挑一个没被其它标签页占用的。
// 生产构建里 import.meta.env.DEV 为假，这一整块连同按钮都不会渲染。
const isDev = import.meta.env.DEV
const demoPassword = '12345678'
const demoRoles = [
  { label: '普通客户', accounts: ['cust_01', 'cust_02', 'cust_03', 'cust_04', 'cust_05', 'cust_06'] },
  { label: 'VIP 客户', accounts: ['vip_01', 'vip_02', 'vip_03', 'vip_04'] },
  { label: '柜员', accounts: ['teller_01', 'teller_02', 'teller_03', 'teller_04'] },
  { label: '管理员', accounts: ['admin_01', 'admin_02'] },
]

// quickLogin 按角色自动分配一个空闲账号并直接登录。
// 先占位再发请求，避免两个标签页在同一瞬间选中同一个账号。
// 登录失败时把占位还回去，保证下次点击还能挑到它。
function quickLogin(item: { label: string; accounts: string[] }): void {
  // 占用信息由 utils/auth 维护，标签页心跳过期后账号会自动释放。
  const picked = pickFreeAccount(item.accounts)
  if (picked === '') {
    ElMessage.warning(`${item.label}的账号都已在其它标签页登录，先关掉一个标签页，或手动输入账号`)
    form.username = item.accounts[0]
    form.password = demoPassword
    return
  }
  claimAccount(picked)
  form.username = picked
  form.password = demoPassword
  void submit(picked)
}

// 支持 /login?as=teller_01 预填账号，配合多标签页演示时少打几次字。
// 只预填不自动提交，避免分享链接被直接登录。
onMounted(() => {
  const as = route.query.as
  if (isDev && typeof as === 'string' && as !== '') {
    form.username = as
    form.password = demoPassword
  }
})

// homeOf 决定登录后落在哪个页面。
// 与注册页保持同一套规则，两个入口的角色落点不会不一致。
// 柜员与管理员通常不用大厅，直接进工作台；普通客户回大厅。
function homeOf(role: string): string {
  if (role === 'admin') {
    return '/admin'
  }
  if (role === 'teller') {
    return '/teller'
  }
  return '/'
}

// submit 校验后登录。
// redirect 由守卫在拦截未登录访问时写入，值来自目标路由的 fullPath。
// 有 redirect 就优先回原页面，否则按角色进入对应首页。
async function submit(picked = ''): Promise<void> {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
    // 自动分配时预填的账号如果校验失败（例如密码被清空），占位要还回去。
    if (picked !== '') {
      releaseAccount(picked)
    }
    return
  }
  // loading 覆盖整个请求周期，按钮期间不可重复点击。
  // 失败时拦截器已经弹过提示，这里只需要把按钮恢复。
  loading.value = true
  try {
    const resp = await user.login({ username: form.username, password: form.password })
    const redirect = route.query.redirect
    if (typeof redirect === 'string' && redirect !== '' && !redirect.startsWith('/login')) {
      void router.replace(redirect)
      return
    }
    void router.replace(homeOf(resp.user.role))
  } catch {
    // 登录失败要把自动占用的账号释放，否则它会被一直当成已占用。
    // 手动输入时 picked 为空串，不能走释放，否则会清掉本标签原有的占用。
    // 这个标签页原本已登录时，把原账号重新占回来，免得别的标签页以为它空闲。
    if (picked !== '') {
      releaseAccount(picked)
      if (user.profile !== null) {
        claimAccount(user.profile.username)
      }
    }
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthCard title="欢迎回来" subtitle="登录后即可取号，游客也可以直接查看排队状态">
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
          placeholder="请输入用户名"
        />
      </el-form-item>

      <el-form-item label="密码" prop="password">
        <el-input
          v-model="form.password"
          type="password"
          size="large"
          autocomplete="current-password"
          show-password
          placeholder="请输入密码"
        />
      </el-form-item>

      <el-button type="primary" size="large" round class="submit" native-type="submit" :loading="loading">
        登录
      </el-button>
    </el-form>

    <div v-if="isDev" class="demo">
      <span class="demo-label">演示账号，点一下直接登录；同一角色多开时自动换下一个账号</span>
      <div class="demo-actions">
        <el-button
          v-for="item in demoRoles"
          :key="item.label"
          size="small"
          round
          :disabled="loading"
          @click="quickLogin(item)"
        >
          {{ item.label }}
        </el-button>
      </div>
    </div>

    <p class="role-note">角色由账号决定，登录后自动进入对应界面</p>

    <template #foot>
      还没有账号？<router-link to="/register" class="link">去注册</router-link>
      <span class="divider">·</span>
      <router-link to="/" class="link">先看看排队情况</router-link>
    </template>
  </AuthCard>
</template>

<style scoped>
.demo {
  margin-top: 14px;
  padding-top: 12px;
  border-top: 1px dashed var(--el-border-color);
}

.demo-label {
  display: block;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.demo-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.auth-form {
  margin-top: 22px;
}

.submit {
  width: 100%;
  margin-top: 6px;
  height: 44px;
  font-size: 14px;
}

.role-note {
  margin: 14px 0 0;
  font-size: 12px;
  color: var(--qb-text-tertiary);
  text-align: center;
}

.link {
  color: var(--qb-blue);
  text-decoration: none;
}

.link:hover {
  text-decoration: underline;
}

.divider {
  margin: 0 6px;
  color: var(--qb-text-tertiary);
}

:deep(.el-form-item__label) {
  font-size: 12.5px;
  color: var(--qb-text-secondary);
  padding-bottom: 4px;
}

:deep(.el-form-item) {
  margin-bottom: 18px;
}
</style>
