<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import AuthCard from '@/components/AuthCard.vue'
import { useUserStore } from '@/store/modules/user'

const router = useRouter()
const user = useUserStore()

const formRef = ref<FormInstance>()
const form = reactive({ username: '', password: '', confirm: '' })

// 确认密码必须和第一次输入一致，服务端只校验长度与格式。
const validateConfirm = (_rule: unknown, value: string, callback: (error?: Error) => void) => {
  if (value !== form.password) {
    callback(new Error('两次输入的密码不一致'))
    return
  }
  callback()
}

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
}
const loading = ref(false)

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
    await user.register({ username: form.username, password: form.password })
    void router.replace('/')
  } catch {
    // 错误提示由请求拦截器统一弹出。
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <AuthCard title="注册">
    <el-form ref="formRef" :model="form" :rules="rules" label-width="72px" @submit.prevent="submit">
      <el-form-item label="用户名" prop="username">
        <el-input v-model="form.username" autocomplete="username" placeholder="3 到 32 位字母数字下划线" />
      </el-form-item>
      <el-form-item label="密码" prop="password">
        <el-input v-model="form.password" type="password" autocomplete="new-password" show-password />
      </el-form-item>
      <el-form-item label="确认密码" prop="confirm">
        <el-input v-model="form.confirm" type="password" autocomplete="new-password" show-password />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :loading="loading" native-type="submit">注册</el-button>
        <el-button link @click="router.push('/login')">已有账号？去登录</el-button>
      </el-form-item>
    </el-form>
  </AuthCard>
</template>
