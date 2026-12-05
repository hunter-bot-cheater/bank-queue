<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import AuthCard from '@/components/AuthCard.vue'
import { useUserStore } from '@/store/modules/user'

const router = useRouter()
const route = useRoute()
const user = useUserStore()

const formRef = ref<FormInstance>()
const form = reactive({ username: '', password: '' })
const rules: FormRules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}
const loading = ref(false)

// submit 校验后登录，成功回到原目标页或大厅。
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
    await user.login({ username: form.username, password: form.password })
    const redirect = route.query.redirect
    void router.replace(typeof redirect === 'string' ? redirect : '/')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthCard title="登录">
    <el-form ref="formRef" :model="form" :rules="rules" label-width="72px" @submit.prevent="submit">
      <el-form-item label="用户名" prop="username">
        <el-input v-model="form.username" autocomplete="username" placeholder="请输入用户名" />
      </el-form-item>
      <el-form-item label="密码" prop="password">
        <el-input
          v-model="form.password"
          type="password"
          autocomplete="current-password"
          show-password
          placeholder="请输入密码"
        />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :loading="loading" native-type="submit">登录</el-button>
        <el-button link @click="router.push('/register')">没有账号？去注册</el-button>
      </el-form-item>
    </el-form>
  </AuthCard>
</template>
