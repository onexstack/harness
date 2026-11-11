---
use: web-frontend
title: Web Frontend Development Standards
short: 'Get the web frontend standards: React 19 + Rsbuild + Wujie micro-frontend, monorepo layout, naming, components, stores, routing, i18n, styling, and commit rules'
group: Web Frontend
---

# Web 前端开发规范

本规范适用于 `harness create console` / `harness create micro` 生成的前端微前端 Monorepo 工程。

## 技术栈（强制）

| 领域 | 技术 | 版本 |
|------|------|------|
| 包管理 / 编排 | pnpm + workspace + Turborepo | pnpm v10.x / turbo v2.x |
| 构建工具 | Rsbuild（基于 Rspack） | v1.x |
| 前端框架 | React | v19.x |
| 状态管理 | Zustand | v5.x |
| 路由 | React Router | v7.x |
| 国际化 | react-i18next | v16.x |
| 样式 | Tailwind CSS v4 + SCSS Modules | - |
| 微前端 | Wujie（WebComponent） | v1 |
| 组件库 | Ant Design | v6.x |
| 代码检查 | ESLint v9 (flat) + Prettier v3 + Stylelint v16+ | - |
| 类型检查 | TypeScript | v5.9.x |

## 环境要求（强制）

- Node.js v24.13.0（严格）、pnpm v10.x，通过 `scripts/check-env.js` 在 preinstall 阶段校验。
- 执行任何终端命令前先 `nvm use 24` 切换到正确 Node 版本。

## 目录结构（强制）

```
apps/            # 应用：main(基座) + 各子应用
packages/        # 共享包
  app-config/    # 统一配置工厂（rsbuild / eslint / stylelint / typescript / wujie / tailwind）
  ui/            # AntD 二次封装组件库（PageCard / ProTable / SearchForm + Storybook）
  auth/          # 认证（LDAP / OIDC）
  mock/          # MSW Mock
  utils/         # 工具函数（date / string / object / array / storage / url）
  sub-app-runtime/ # 子应用运行时（createSubApp / defineConfig）
  api-client/    # OpenAPI SDK + nexus-api CLI
turbo/           # Turborepo 生成器（templates/ + config.ts）
```

子应用内部结构：

```
src/
├── pages/PageName/{index.tsx, styles.module.scss, components/, hooks/}
├── layouts/          # 布局组件
├── hooks/            # 自定义 Hooks
├── store/            # Zustand Store
├── api/              # API（由 gen:api 生成）
├── mock/             # MSW handlers
├── i18n/locales/     # zh-CN.json / en-US.json
└── styles/index.scss # 全局样式
```

## 命名规范（强制）

- 组件 / 页面：PascalCase（`UserList.tsx`、`PageCard/index.tsx`）
- 工具函数：camelCase（`formatDate.ts`）
- 样式文件：固定 `styles.module.scss`
- 类型定义：与源文件同名或 `types.ts`
- Hook：`use` 前缀（`useAuth`、`useMenu`）
- 常量：UPPER_CASE

## 组件编写规范（建议）

```tsx
import { type FC } from 'react';
import { clsx } from 'clsx';
import styles from './styles.module.scss';

export interface MyComponentProps {
  /** 属性说明 */
  title: string;
  className?: string;
}

export const MyComponent: FC<MyComponentProps> = ({ title, className }) => {
  return <div className={clsx(styles.container, className)}>{title}</div>;
};

export default MyComponent;
```

- 使用 `FC<Props>` + 具名导出 + 默认导出；props 用 interface + JSDoc。

## Zustand Store 规范（建议）

```typescript
import { create } from 'zustand';
import { persist, createJSONStorage } from 'zustand/middleware';

interface UserState {
  user: User | null;
  setUser: (user: User | null) => void;
}

export const useUserStore = create<UserState>()(
  persist(
    (set) => ({ user: null, setUser: (user) => set({ user }) }),
    { name: 'user-storage', storage: createJSONStorage(() => localStorage) }
  )
);
```

## 样式规范（建议）

1. 优先 Tailwind 原子类；复杂 / 可复用样式用 SCSS Modules。
2. 用 `clsx` 合并类名；复用 `@nexus/ui` 的 SCSS 变量与 mixins。

## 路由规范（强制）

- 页面用 `lazy(() => import(...))` 懒加载。
- 子应用路由在 `src/routes/config.ts` 的 `routeConfig` 数组配置，`meta.title` / `meta.icon` 自动生成菜单。
- 主应用通过 `apps/main/src/hooks/useSubAppConfig.ts` 的 `subAppConfigs` 注册子应用。

## 微前端开发（Wujie）（强制）

- 子应用入口 `createSubApp(config)` 由 `@nexus/sub-app-runtime` 提供，业务只改 `app.config.tsx`。
- 主应用用 `WujieReact` 挂载子应用（`sync` + 生命周期回调）。
- 子应用通过 `window.__POWERED_BY_WUJIE__` 自动识别微前端 / 独立双模式。
- 主子通信：主应用 `bus.$emit(name, data)`，子应用 `window.$wujie?.bus.$on(name, cb)`。

## API SDK 生成（建议）

- 每个应用通过 `pnpm gen:api`（底层 `nexus-api generate`，基于 `@hey-api/openapi-ts`）从 OpenAPI 生成；`generated/` 每次清理重建，自定义 `client.ts` 不覆盖。

## Git 提交规范（强制）

- Conventional Commits：`<type>(<scope>): <subject>`。
- 类型：feat / fix / docs / style / refactor / perf / test / build / ci / chore / revert。
- 使用 `pnpm commit`（Commitizen）而非 `git commit`；提交前 lint-staged 自动检查。

## 端口分配（参考）

- 主应用 main：3000；子应用从 3001 起递增；Storybook：6006。

## 常用命令（参考）

```bash
pnpm dev                 # 启动所有应用
pnpm dev --filter @nexus/main  # 启动指定应用
pnpm build / lint / typecheck / format
pnpm gen:app             # 生成新子应用（等价 harness create micro）
pnpm gen:page            # 生成新页面
```
