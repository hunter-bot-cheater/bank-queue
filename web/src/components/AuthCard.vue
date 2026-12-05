<script setup lang="ts">
// 登录与注册共用的卡片外壳。
// 内部表单由各页面自己写，卡片只负责居中与标题。
defineProps<{ title: string }>()
</script>

<template>
  <div class="auth-wrap">
    <el-card class="auth-card" shadow="always">
      <template #header>
        <div class="auth-title">{{ title }}</div>
      </template>
      <slot />
    </el-card>
  </div>
</template>

<style scoped>
.auth-wrap {
  display: flex;
  justify-content: center;
  padding-top: 48px;
}

.auth-card {
  width: 420px;
  max-width: 100%;
}

.auth-title {
  font-size: 18px;
  font-weight: 600;
  text-align: center;
}
</style>
