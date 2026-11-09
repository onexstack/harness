# @nexus/mock

基于 [MSW (Mock Service Worker)](https://mswjs.io/) 的 API Mock 解决方案。

## 特性

- 🔄 **网络层拦截** - 使用 Service Worker 在浏览器网络层拦截请求
- 🎯 **类型安全** - 完整的 TypeScript 支持
- 🔌 **无侵入** - 不修改业务代码，对 HTTP 客户端透明
- 🎨 **可扩展** - 预置常用 handlers，支持自定义扩展
- 🔧 **开发友好** - 请求在 DevTools Network 面板可见
- ⚡ **微前端兼容** - 主应用注册后，所有子应用自动生效

## 快速开始

### 1. 安装依赖

```bash
pnpm add @nexus/mock msw -D
```

### 2. 初始化 Service Worker

在应用根目录执行：

```bash
npx msw init public --save
```

这会在 `public` 目录生成 `mockServiceWorker.js` 文件。

### 3. 创建 Mock Handlers

创建 `src/mock/handlers.ts`：

```typescript
import { http } from 'msw';
import { handlers as baseHandlers } from '@nexus/mock/handlers';
import { success, paginated, getPaginationParams } from '@nexus/mock';

// 应用特定的 handlers
const appHandlers = [
  http.get('/api/my-resource', async () => {
    return success({ message: 'Hello Mock!' });
  }),

  http.get('/api/items', async ({ request }) => {
    const items = [
      { id: 1, name: 'Item 1' },
      { id: 2, name: 'Item 2' },
    ];
    const pagination = getPaginationParams(request);
    return paginated(items, pagination);
  }),
];

// 导出所有 handlers（包含基础 + 自定义）
export const handlers = [
  ...baseHandlers, // 认证、用户等基础接口
  ...appHandlers,
];
```

### 4. 创建 Mock 启动入口

创建 `src/mock/index.ts`：

```typescript
import { createMockStarter } from '@nexus/mock/browser';
import { handlers } from './handlers';

export const startMock = createMockStarter({
  handlers,
  onUnhandledRequest: 'bypass', // 未匹配请求放行到真实 API
});

export { handlers };
```

### 5. 在应用入口集成

```typescript
// main.tsx
import { createWujieEntry } from '@nexus/app-config/wujie';
import { App } from './App';
import { startMock } from './mock';

createWujieEntry({
  render: () => <App />,
  setupMock: startMock, // 开发环境自动启用
});
```

## 控制 Mock 开关

Mock 默认在开发环境启用。可通过以下方式控制：

### 环境变量

**使用 `PUBLIC_` 前缀**（Rsbuild 推荐，避免与 Vite 混淆）：

```bash
# 禁用 Mock
PUBLIC_MOCK_ENABLED=false pnpm dev

# 强制启用（即使生产环境）
PUBLIC_MOCK_ENABLED=true pnpm build
```

### localStorage（运行时调试）

```javascript
// 禁用 Mock
localStorage.setItem('mock-enabled', 'false');
location.reload();

// 启用 Mock
localStorage.setItem('mock-enabled', 'true');
location.reload();
```

## 预置 Handlers

`@nexus/mock/handlers` 提供以下预置接口：

### 认证相关

| 接口                 | 方法 | 说明         |
| -------------------- | ---- | ------------ |
| `/api/auth/login`    | POST | 登录         |
| `/api/auth/logout`   | POST | 登出         |
| `/api/auth/userinfo` | GET  | 获取用户信息 |
| `/api/auth/refresh`  | POST | 刷新 Token   |

**测试账户：**

- `admin` / `admin123` - 管理员
- `user` / `user123` - 普通用户

### 用户管理

| 接口             | 方法   | 说明             |
| ---------------- | ------ | ---------------- |
| `/api/users`     | GET    | 用户列表（分页） |
| `/api/users/:id` | GET    | 用户详情         |
| `/api/users`     | POST   | 创建用户         |
| `/api/users/:id` | PUT    | 更新用户         |
| `/api/users/:id` | DELETE | 删除用户         |

### 通用接口

| 接口               | 方法 | 说明       |
| ------------------ | ---- | ---------- |
| `/api/health`      | GET  | 健康检查   |
| `/api/config`      | GET  | 系统配置   |
| `/api/enums/:type` | GET  | 获取枚举值 |

## 工具函数

```typescript
import {
  success, // 成功响应
  error, // 错误响应
  httpError, // HTTP 错误响应
  paginated, // 分页响应
  delay, // 延迟
  randomDelay, // 随机延迟
  getPaginationParams, // 获取分页参数
  getPathParams, // 获取路径参数
  getAuthToken, // 获取 Token
  isAuthenticated, // 检查认证状态
} from '@nexus/mock';
```

### 响应示例

```typescript
import { http } from 'msw';
import { success, error, paginated, getPaginationParams } from '@nexus/mock';

const handlers = [
  // 成功响应
  http.get('/api/hello', () => {
    return success({ message: 'Hello!' });
  }),

  // 错误响应
  http.post('/api/fail', () => {
    return error('操作失败', 50001);
  }),

  // 分页响应
  http.get('/api/list', ({ request }) => {
    const items = Array.from({ length: 100 }, (_, i) => ({
      id: i + 1,
      name: `Item ${i + 1}`,
    }));
    return paginated(items, getPaginationParams(request));
  }),
];
```

## 自定义数据生成

使用 `@faker-js/faker` 生成测试数据：

```typescript
import { faker } from '@faker-js/faker/locale/zh_CN';

const users = Array.from({ length: 50 }, () => ({
  id: faker.string.uuid(),
  name: faker.person.fullName(),
  email: faker.internet.email(),
  avatar: faker.image.avatar(),
  createdAt: faker.date.past().toISOString(),
}));
```

## 运行时操作

```typescript
import { use, resetHandlers, stopMock } from '@nexus/mock/browser';
import { http } from 'msw';

// 运行时添加 handler
use(http.get('/api/temp', () => success({ temp: true })));

// 重置所有 handlers
resetHandlers();

// 停止 Mock
stopMock();
```

## 微前端场景

在微前端架构中，只需在 **主应用** 注册 Service Worker，所有子应用的请求都会被拦截。

```typescript
// 主应用 main.tsx
import { setupMock } from '@nexus/mock/browser';
import { handlers } from './mock/handlers';

await setupMock({ handlers });

// 子应用无需额外配置，自动使用主应用的 Mock
```

## 常见问题

### Service Worker 注册失败

确保 `mockServiceWorker.js` 文件在正确的 public 目录，且开发服务器可以访问。

### Mock 在生产环境意外启用

检查是否设置了 `PUBLIC_MOCK_ENABLED=true`，或 localStorage 中有 `mock-enabled=true`。

### 部分请求不被拦截

检查 handler 的路径是否匹配。使用 `onUnhandledRequest: 'warn'` 可在控制台看到未匹配的请求。

## 相关链接

- [MSW 官方文档](https://mswjs.io/docs/)
- [@faker-js/faker](https://fakerjs.dev/)
