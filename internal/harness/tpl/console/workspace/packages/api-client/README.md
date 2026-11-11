# @nexus/api-client

与 `@nexus/sub-app-runtime` 深度集成的 API 客户端生成工具，基于 OpenAPI 规范自动生成类型安全的 API 调用代码。

## 特性

- ✨ **零配置使用**：API 配置合并在 `app.config.tsx` 中，Token/401 自动处理
- 🎯 **类型安全**：完整的 TypeScript 类型支持
- 🔧 **深度集成**：与 `sub-app-runtime` 的 `auth` 配置自动集成
- 🚀 **标准 Axios**：基于标准 axios，易于理解和扩展
- 🎨 **自动拦截器**：Token 和 401 处理从 `auth` 配置自动推断

## 安装

```bash
pnpm add @nexus/api-client axios
pnpm add -D @hey-api/openapi-ts
```

## 快速开始

### 1. 在 app.config.tsx 中配置 API

```tsx
// app.config.tsx
import { defineConfig } from '@nexus/sub-app-runtime';

export default defineConfig({
  name: 'my-app',

  routes: [...],

  auth: {
    storagePrefix: 'nexus_my-app',
    // ... 其他认证配置
  },

  // API 配置
  api: {
    // OpenAPI 文档源（用于 gen:api 命令）
    openapi: 'https://api.example.com/openapi.json',
    // API 基础 URL（使用 process.env，Rsbuild 推荐方式）
    baseURL: process.env.PUBLIC_API_BASE_URL || '/api',
    // 请求超时时间（毫秒）
    timeout: 30000,
    // Token 和 401 处理自动从 auth 配置推断，无需手动配置！
  },
});
```

### 2. 生成 API 代码

```bash
# 从 app.config.tsx 读取 openapi 配置
pnpm gen:api

# 或指定 OpenAPI 源
pnpm gen:api --input ./openapi.json
```

### 3. 使用 API

```typescript
// 直接导入使用，无需任何初始化代码
import { getUsers, createUser, getUserById } from '@/api';

// 获取用户列表 - Token 自动添加，401 自动处理
const { data } = await getUsers({
  query: { page: 1, pageSize: 10 },
});

// 创建用户
const { data: newUser } = await createUser({
  body: {
    name: 'John Doe',
    email: 'john@example.com',
  },
});

// 获取用户详情
const { data: user } = await getUserById({
  path: { id: '123' },
});
```

## 生成的文件结构

```
src/api/
├── index.ts              # 导出入口
└── generated/            # 自动生成目录
    ├── client.gen.ts     # axios 客户端（自动读取 app.config）
    ├── types.gen.ts      # TypeScript 类型定义
    └── sdk.gen.ts        # API 函数
```

## 配置说明

### app.config.tsx 中的 api 配置

```typescript
interface ApiConfig {
  /** OpenAPI 文档源 URL 或文件路径（用于 CLI 生成） */
  openapi?: string;

  /** API 基础 URL */
  baseURL: string;

  /** 请求超时时间（毫秒），默认 30000 */
  timeout?: number;

  /** 默认请求头 */
  headers?: Record<string, string>;

  /**
   * 自定义获取 Token 函数（可选）
   * 不提供时自动从 auth.storagePrefix 推断：
   * () => localStorage.getItem(`${auth.storagePrefix}_token`)
   */
  getToken?: () => string | null | Promise<string | null>;

  /**
   * 自定义 401 处理函数（可选）
   * 不提供时触发 'nexus:auth:unauthorized' 事件
   */
  onUnauthorized?: () => void;

  /**
   * 全局错误处理（可选）
   */
  onError?: (error: Error) => void;
}
```

### 配置优先级

OpenAPI 源的读取优先级：

1. CLI `--input` 参数（最高优先级）
2. `app.config.tsx` 中的 `api.openapi` 字段
3. `package.json` 中的 `nexus.api.openapi` 字段

### CLI 参数

```bash
nexus-api generate [options]

选项:
  --input, -i    OpenAPI JSON 文件路径或 URL（可选，可从配置读取）
  --output, -o   输出目录名称（默认: api）
  --clean, -c    生成前清理 generated 目录（默认: true）
  --no-clean     不清理目录
  --help, -h     显示帮助信息
```

## 自动处理

### Token 自动注入

如果没有配置 `api.getToken`，会自动从 `auth.storagePrefix` 推断：

```typescript
// 自动生成的 getToken 逻辑
const key = `${appConfig.auth.storagePrefix}_token`;
return localStorage.getItem(key);
```

### 401 自动处理

如果没有配置 `api.onUnauthorized`，会触发全局事件：

```typescript
// 自动生成的 onUnauthorized 逻辑
window.dispatchEvent(new CustomEvent('nexus:auth:unauthorized'));
```

`@nexus/auth` 的 `AuthProvider` 会监听此事件并自动处理登出流程。

## 自定义配置示例

### 自定义 Token 获取

```tsx
api: {
  baseURL: '/api',
  getToken: async () => {
    // 从其他地方获取 token
    const session = await getSession();
    return session?.accessToken;
  },
},
```

### 自定义 401 处理

```tsx
api: {
  baseURL: '/api',
  onUnauthorized: () => {
    // 自定义处理逻辑
    message.error('登录已过期，请重新登录');
    window.location.href = '/login';
  },
},
```

### 自定义错误处理

```tsx
api: {
  baseURL: '/api',
  onError: (error) => {
    // 全局错误提示
    message.error(error.message || '请求失败');
  },
},
```

### 自定义请求头

```tsx
api: {
  baseURL: '/api',
  headers: {
    'X-Custom-Header': 'value',
    'Accept-Language': 'zh-CN',
  },
},
```

## 工作流程

```
┌─────────────────────────────────────────────────────────────┐
│                      app.config.tsx                         │
│  ┌─────────────────────────────────────────────────────┐   │
│  │  api: {                                              │   │
│  │    openapi: 'https://...',  ←── gen:api 读取        │   │
│  │    baseURL: '/api',         ←── 客户端使用          │   │
│  │  }                                                   │   │
│  │  auth: {                                             │   │
│  │    storagePrefix: '...',    ←── Token 自动推断      │   │
│  │  }                                                   │   │
│  └─────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                    pnpm gen:api                             │
│  1. 读取 app.config.tsx 中的 api.openapi                    │
│  2. 调用 @hey-api/openapi-ts 生成代码                       │
│  3. 配置客户端拦截器（Token/401）                           │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                    src/api/generated/                       │
│  ┌─────────────────┐  ┌─────────────────┐                  │
│  │  sdk.gen.ts     │  │  types.gen.ts   │                  │
│  │  API 函数        │  │  类型定义        │                  │
│  └─────────────────┘  └─────────────────┘                  │
│  ┌─────────────────────────────────────────┐               │
│  │  client.gen.ts                          │               │
│  │  axios 客户端 + 拦截器                   │               │
│  │  (自动从 app.config 读取配置)            │               │
│  └─────────────────────────────────────────┘               │
└─────────────────────────────────────────────────────────────┘
                              │
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                    业务代码使用                              │
│                                                             │
│  import { getUsers } from '@/api';                         │
│                                                             │
│  // 直接调用，Token/401 自动处理                            │
│  const { data } = await getUsers({ query: { page: 1 } });  │
└─────────────────────────────────────────────────────────────┘
```

## 迁移指南

### 从旧版本迁移

如果你之前使用的是独立的 `api.config.ts` 文件：

1. 将 `api.config.ts` 中的配置迁移到 `app.config.tsx` 的 `api` 字段
2. 删除 `src/api/api.config.ts` 文件
3. 重新运行 `pnpm gen:api`

**旧版本：**

```
src/api/
├── api.config.ts    # 独立配置文件
├── index.ts
└── generated/
```

**新版本：**

```
src/
├── app.config.tsx   # API 配置合并在这里
└── api/
    ├── index.ts
    └── generated/
```

## 开发

```bash
# 构建
pnpm build

# 开发模式
pnpm dev

# 类型检查
pnpm typecheck

# 代码检查
pnpm lint
```

## License

MIT
