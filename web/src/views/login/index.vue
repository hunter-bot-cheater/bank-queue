<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import AuthCard from '@/components/AuthCard.vue'
import { useUserStore } from '@/store/modules/user'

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
async function submit(): Promise<void> {
  if (!formRef.value) {
    return
  }
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) {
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
    // 错误提示由请求拦截器统一弹出。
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

    <p class="role-note">角色由账号决定，登录后自动进入对应界面</p>

    <template #foot>
      还没有账号？<router-link to="/register" class="link">去注册</router-link>
      <span class="divider">·</span>
      <router-link to="/" class="link">先看看排队情况</router-link>
    </template>
  </AuthCard>
</template>

<style scoped>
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
