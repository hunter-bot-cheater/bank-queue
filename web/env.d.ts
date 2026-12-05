/// <reference types="vite/client" />

// 环境变量只用到 API 基址，按 Vite 约定以 VITE_ 开头。
interface ImportMetaEnv {
  readonly VITE_API_BASE_URL?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
