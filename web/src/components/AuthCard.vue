<script setup lang="ts">
// 登录与注册共用的外壳。
// 只负责居中、背景光斑与标题排版，表单内容由各页面通过默认插槽传入。
// 底部链接单独开一个具名插槽，避免页面自己再写一套间距。
defineProps<{
  title: string
  subtitle?: string
}>()
</script>

<template>
  <div class="auth-page">
    <!-- 两个模糊色块做背景，纯灰底加一层柔和光晕，避免整页死板 -->
    <div class="halo halo-blue" />
    <div class="halo halo-warm" />

    <div class="auth-card q-rise">
      <router-link to="/" class="auth-brand">
        <span class="brand-mark">Q</span>
        <span>银行叫号</span>
      </router-link>

      <h1 class="auth-title">{{ title }}</h1>
      <p v-if="subtitle" class="auth-subtitle">{{ subtitle }}</p>

      <slot />
    </div>

    <div class="auth-foot">
      <slot name="foot" />
    </div>
  </div>
</template>

<style scoped>
.auth-page {
  position: relative;
  min-height: calc(100vh - 56px);
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 32px 20px 48px;
  overflow: hidden;
}

.halo {
  position: absolute;
  border-radius: 50%;
  filter: blur(80px);
  opacity: 0.55;
  pointer-events: none;
}

.halo-blue {
  width: 420px;
  height: 420px;
  top: -80px;
  left: calc(50% - 380px);
  background: rgba(0, 113, 227, 0.22);
}

.halo-warm {
  width: 360px;
  height: 360px;
  bottom: -60px;
  right: calc(50% - 360px);
  background: rgba(255, 159, 10, 0.16);
}

/* 上下都留 auto 边距：内容不足时垂直居中，内容超高时从顶部开始并可滚动，
   避免 flex 居中在内容溢出时把标题顶出可视区 */
.auth-card {
  position: relative;
  margin-top: auto;
  width: 100%;
  max-width: 420px;
  background: rgba(255, 255, 255, 0.86);
  backdrop-filter: saturate(180%) blur(20px);
  -webkit-backdrop-filter: saturate(180%) blur(20px);
  border-radius: 26px;
  padding: 30px 32px 26px;
  box-shadow: 0 20px 60px rgba(0, 0, 0, 0.12);
}

.auth-brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  font-weight: 500;
  color: var(--qb-text-secondary);
  text-decoration: none;
}

.brand-mark {
  width: 24px;
  height: 24px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  font-size: 13px;
  font-weight: 700;
  color: #fff;
  background: linear-gradient(160deg, #2f8bf5, #0066cc);
}

.auth-title {
  margin: 20px 0 0;
  font-size: 30px;
  font-weight: 600;
  letter-spacing: -0.03em;
}

.auth-subtitle {
  margin: 8px 0 0;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--qb-text-secondary);
}

.auth-foot {
  position: relative;
  margin-top: 18px;
  margin-bottom: auto;
  font-size: 12.5px;
  color: var(--qb-text-tertiary);
}

@media (max-width: 480px) {
  .auth-card {
    padding: 28px 22px 24px;
    border-radius: 22px;
  }

  .auth-title {
    font-size: 26px;
  }
}
</style>
