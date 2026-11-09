# @nexus/sub-app-runtime

Nexus 微前端平台的子应用运行时框架。封装了所有核心逻辑，提供简洁的配置式 API。

## 特性

- 🚀 **极简入口** - 只需 2 行代码即可启动应用
- 📦 **配置驱动** - 通过配置文件定义路由、菜单、认证等
- 🔒 **核心封装** - 用户无需关心底层实现，专注业务开发
- 🔄 **易于升级** - 核心逻辑由包统一管理，升级只需更新版本
- 🎨 **可扩展** - 支持自定义布局、主题、扩展状态等
- 🍭 **菜单自动生成** - 从路由配置自动生成菜单

## 快速开始

### 1. 使用生成器创建应用（推荐）

```bash
# 在 Monorepo 根目录执行
pnpm gen:app
```

按提示输入应用名称、端口号等信息，即可生成完整的应用结构。

### 2. 手动安装依赖

```bash
pnpm add @nexus/sub-app-runtime
```

### 3. 创建配置文件

```tsx
// src/app.config.ts
import { defineConfig } from '@nexus/sub-app-runtime';
import { DashboardOutlined, UserOutlined, SettingOutlined } from '@ant-design/icons';

export default defineConfig({
  name: 'my-app',

  // 路由配置
  routes: [
    { path: '/', redirect: '/dashboard', index: true },
    {
      path: 'dashboard',
      component: () => import('@/pages/Dashboard'),
      meta: { title: 'Dashboard', icon: <DashboardOutlined /> },
    },
    {
      path: 'users',
      component: () => import('@/pages/UserList'),
      meta: { title: '用户管理', icon: <UserOutlined /> },
    },
    {
      path: 'settings',
      meta: { title: '系统设置', icon: <SettingOutlined /> },
      children: [
        {
          path: 'profile',
          component: () => import('@/pages/Settings/Profile'),
          meta: { title: '个人资料' },
        },
        {
          path: 'security',
          component: () => import('@/pages/Settings/Security'),
          meta: { title: '安全设置' },
        },
      ],
    },
  ],

  // 认证配置
  auth: {
    provider: 'ldap',
    storage: 'localStorage',
    storagePrefix: 'nexus_my-app',
    ldap: {
      loginEndpoint: '/api/auth/login',
      userInfoEndpoint: '/api/auth/userinfo',
    },
  },

  // 主题配置（可选）
  theme: {
    primaryColor: '#1677ff',
    borderRadius: 6,
  },
});
```

### 4. 创建入口文件

```ts
// src/main.ts
import { createSubApp } from '@nexus/sub-app-runtime';
import config from './app.config';
import './styles/index.scss';

createSubApp(config);
```

### 5. 创建页面

```tsx
// src/pages/Dashboard/index.tsx
export default function Dashboard() {
  return <div>Welcome to Dashboard!</div>;
}
```

## 配置选项

### SubAppConfig

| 属性        | 类型                  | 必填 | 说明                                 |
| ----------- | --------------------- | ---- | ------------------------------------ |
| `name`      | `string`              | ✅   | 应用名称，用于存储 key 等            |
| `routes`    | `RouteConfig[]`       | ✅   | 路由配置                             |
| `auth`      | `AuthConfig`          | ✅   | 认证配置                             |
| `menu`      | `MenuItem[]`          |      | 菜单配置，不提供则从 routes 自动生成 |
| `theme`     | `ThemeConfig`         |      | 主题配置                             |
| `i18n`      | `I18nConfig`          |      | 国际化配置                           |
| `layout`    | `LayoutConfig`        |      | 布局配置                             |
| `setupMock` | `() => Promise<void>` |      | Mock 启动函数                        |
| `loginPath` | `string`              |      | 登录页路径，默认 '/login'            |
| `homePath`  | `string`              |      | 首页路径，默认 '/dashboard'          |

### RouteConfig

| 属性        | 类型                                        | 说明               |
| ----------- | ------------------------------------------- | ------------------ |
| `path`      | `string`                                    | 路由路径           |
| `component` | `() => Promise<{ default: ComponentType }>` | 页面组件（懒加载） |
| `children`  | `RouteConfig[]`                             | 子路由             |
| `redirect`  | `string`                                    | 重定向目标         |
| `index`     | `boolean`                                   | 是否为索引路由     |
| `meta`      | `RouteMeta`                                 | 路由元信息         |

### RouteMeta

| 属性          | 类型        | 说明                         |
| ------------- | ----------- | ---------------------------- |
| `title`       | `string`    | 页面标题（用于菜单和面包屑） |
| `icon`        | `ReactNode` | 菜单图标                     |
| `hidden`      | `boolean`   | 是否在菜单中隐藏             |
| `requireAuth` | `boolean`   | 是否需要认证，默认 true      |
| `permissions` | `string[]`  | 权限标识                     |

### ThemeConfig

| 属性            | 类型                  | 说明          |
| --------------- | --------------------- | ------------- |
| `primaryColor`  | `string`              | 主色调        |
| `borderRadius`  | `number`              | 边框圆角      |
| `logo`          | `ReactNode \| string` | 应用 Logo     |
| `collapsedLogo` | `ReactNode \| string` | 折叠时的 Logo |

### LayoutConfig

| 属性                  | 类型                                     | 说明                    |
| --------------------- | ---------------------------------------- | ----------------------- |
| `component`           | `ComponentType<{ children: ReactNode }>` | 自定义布局组件          |
| `headerExtra`         | `ReactNode`                              | Header 右侧额外内容     |
| `siderHeader`         | `ReactNode`                              | Sider 顶部内容          |
| `siderFooter`         | `ReactNode`                              | Sider 底部内容          |
| `showHeader`          | `boolean`                                | 是否显示 Header         |
| `showSider`           | `boolean`                                | 是否显示 Sider          |
| `siderWidth`          | `number`                                 | Sider 宽度，默认 200    |
| `siderCollapsedWidth` | `number`                                 | Sider 折叠宽度，默认 80 |

## Hooks

### 应用配置

```tsx
import { useAppConfig, useAppName } from '@nexus/sub-app-runtime';

function MyComponent() {
  const config = useAppConfig(); // 获取完整配置
  const appName = useAppName(); // 获取应用名称
  // ...
}
```

### 应用状态

```tsx
import {
  useAppStore,
  useAppStoreSelector,
  useCollapsed,
  useTheme,
  useLocale,
} from '@nexus/sub-app-runtime';

// 方式一：获取完整状态
function Sidebar() {
  const { collapsed, toggleCollapsed, theme, locale } = useAppStore();
  return (
    <div className={collapsed ? 'w-16' : 'w-64'}>
      <button onClick={toggleCollapsed}>Toggle</button>
    </div>
  );
}

// 方式二：使用选择器（性能优化）
function ThemeIndicator() {
  const theme = useAppStoreSelector(state => state.theme);
  return <span>Current theme: {theme}</span>;
}

// 方式三：使用专用 hooks
function Settings() {
  const [collapsed, toggleCollapsed] = useCollapsed();
  const [theme, setTheme] = useTheme();
  const [locale, setLocale] = useLocale();

  return (
    <div>
      <Switch
        checked={theme === 'dark'}
        onChange={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
      />
      <Select value={locale} onChange={setLocale}>
        <Option value="zh-CN">中文</Option>
        <Option value="en-US">English</Option>
      </Select>
    </div>
  );
}
```

### 菜单和路由

```tsx
import { useMenu, useRoutes, useLoginPath, useHomePath } from '@nexus/sub-app-runtime';

function AppMenu() {
  const menu = useMenu(); // 获取菜单配置（自动生成或用户配置）
  const routes = useRoutes(); // 获取路由配置
  const loginPath = useLoginPath(); // 获取登录页路径
  const homePath = useHomePath(); // 获取首页路径

  return <Menu items={menu} />;
}
```

### 与 @nexus/auth 配合使用

```tsx
import { useAuth, useUser, usePermission } from '@nexus/auth';

function UserProfile() {
  const user = useUser();
  const { logout } = useAuth();
  const { hasPermission } = usePermission();

  return (
    <div>
      <Avatar src={user?.avatar} />
      <span>{user?.name}</span>
      {hasPermission('admin') && <AdminBadge />}
      <Button onClick={logout}>退出</Button>
    </div>
  );
}
```

## 高级用法

### 自定义菜单

如果路由的 `meta` 不能满足菜单需求，可以手动配置 `menu`：

```tsx
export default defineConfig({
  // ...
  routes: [
    /* ... */
  ],

  // 完全自定义菜单
  menu: [
    {
      key: '/dashboard',
      icon: <DashboardOutlined />,
      label: '工作台',
    },
    {
      key: 'user-management',
      icon: <UserOutlined />,
      label: '用户管理',
      children: [
        { key: '/users', label: '用户列表' },
        { key: '/roles', label: '角色管理' },
      ],
    },
  ],
});
```

### 自定义布局

```tsx
// 方式一：使用布局插槽
export default defineConfig({
  // ...
  layout: {
    headerExtra: <NotificationBell />,
    siderFooter: <AppVersion />,
  },
});

// 方式二：完全自定义布局
import MyCustomLayout from './layouts/MyCustomLayout';

export default defineConfig({
  // ...
  layout: {
    component: MyCustomLayout,
  },
});
```

自定义布局组件示例：

```tsx
// src/layouts/MyCustomLayout.tsx
import { Outlet } from 'react-router';
import { useMenu, useAppStore } from '@nexus/sub-app-runtime';
import { useUser } from '@nexus/auth';

export default function MyCustomLayout() {
  const menu = useMenu();
  const { collapsed } = useAppStore();
  const user = useUser();

  return (
    <div className="my-layout">
      <header>
        <Logo />
        <UserAvatar user={user} />
      </header>
      <aside className={collapsed ? 'collapsed' : ''}>
        <Menu items={menu} />
      </aside>
      <main>
        <Outlet />
      </main>
    </div>
  );
}
```

### 隐藏菜单项

```tsx
export default defineConfig({
  routes: [
    {
      path: 'user-detail/:id',
      component: () => import('@/pages/UserDetail'),
      meta: {
        title: '用户详情',
        hidden: true, // 不显示在菜单中
      },
    },
  ],
});
```

### 配置认证

#### LDAP 认证

```tsx
export default defineConfig({
  auth: {
    provider: 'ldap',
    storage: 'localStorage',
    storagePrefix: 'nexus_my-app',
    ldap: {
      loginEndpoint: '/api/auth/login',
      userInfoEndpoint: '/api/auth/userinfo',
      logoutEndpoint: '/api/auth/logout',
      refreshEndpoint: '/api/auth/refresh',
      timeout: 30000,
    },
    onLoginSuccess: (user, token) => {
      console.log('Login success:', user.name);
    },
    onLogout: () => {
      console.log('Logged out');
    },
    onAuthError: error => {
      message.error(error.message);
    },
    onSessionExpired: () => {
      Modal.confirm({
        title: '会话已过期',
        content: '请重新登录',
        onOk: () => (window.location.href = '/login'),
      });
    },
  },
});
```

#### OIDC 认证

```tsx
export default defineConfig({
  auth: {
    provider: 'oidc',
    storage: 'localStorage',
    storagePrefix: 'nexus_my-app',
    oidc: {
      authority: 'https://sso.company.com',
      clientId: 'my-app-client-id',
      redirectUri: `${window.location.origin}/auth/callback`,
      postLogoutRedirectUri: `${window.location.origin}/login`,
      scope: 'openid profile email',
      automaticSilentRenew: true,
    },
  },
});
```

### 配置 Mock

```tsx
// src/mock/handlers.ts
import { http, HttpResponse } from 'msw';

export const handlers = [
  // 模拟获取用户列表
  http.get('/api/users', () => {
    return HttpResponse.json([
      { id: 1, name: 'Alice' },
      { id: 2, name: 'Bob' },
    ]);
  }),

  // 模拟创建用户
  http.post('/api/users', async ({ request }) => {
    const data = await request.json();
    return HttpResponse.json({ id: 3, ...data }, { status: 201 });
  }),
];
```

```tsx
// src/mock/index.ts
import { createMockStarter } from '@nexus/mock/browser';
import { handlers } from './handlers';

export const startMock = createMockStarter({ handlers });
```

```tsx
// app.config.ts
import { startMock } from './mock';

export default defineConfig({
  // ...
  setupMock: startMock,
});
```

## 最佳实践

### 1. 路由组织

```tsx
// 推荐：按功能模块组织
routes: [
  // 首页
  { path: '/', redirect: '/dashboard', index: true },
  { path: 'dashboard', component: () => import('@/pages/Dashboard'), meta: { title: '首页' } },

  // 用户模块
  {
    path: 'users',
    meta: { title: '用户管理', icon: <UserOutlined /> },
    children: [
      { path: '', redirect: 'list' },
      { path: 'list', component: () => import('@/pages/User/List'), meta: { title: '用户列表' } },
      {
        path: ':id',
        component: () => import('@/pages/User/Detail'),
        meta: { title: '用户详情', hidden: true },
      },
      {
        path: 'create',
        component: () => import('@/pages/User/Create'),
        meta: { title: '创建用户', hidden: true },
      },
    ],
  },
];
```

### 2. 页面组件结构

```
src/pages/
├── Dashboard/
│   ├── index.tsx           # 页面组件
│   ├── styles.module.scss  # 页面样式
│   ├── components/         # 页面私有组件（可选）
│   │   └── StatCard.tsx
│   └── hooks/              # 页面私有 hooks（可选）
│       └── useDashboardData.ts
```

### 3. 业务状态管理

```tsx
// src/store/user.ts
import { create } from 'zustand';

interface UserState {
  users: User[];
  loading: boolean;
  fetchUsers: () => Promise<void>;
}

export const useUserStore = create<UserState>(set => ({
  users: [],
  loading: false,
  fetchUsers: async () => {
    set({ loading: true });
    try {
      const users = await UserService.getList();
      set({ users });
    } finally {
      set({ loading: false });
    }
  },
}));
```

### 4. 使用运行时 hooks 而非自建 store

```tsx
// ❌ 不推荐：自己管理主题/语言状态
const [theme, setTheme] = useState('light');

// ✅ 推荐：使用运行时提供的 hooks
import { useTheme, useLocale } from '@nexus/sub-app-runtime';

const [theme, setTheme] = useTheme();
const [locale, setLocale] = useLocale();
```

### 5. 懒加载页面

```tsx
// ✅ 正确：使用动态 import
{ path: 'dashboard', component: () => import('@/pages/Dashboard') }

// ❌ 错误：直接导入
import Dashboard from '@/pages/Dashboard';
{ path: 'dashboard', element: <Dashboard /> }
```

## 从旧版本迁移

如果你的应用使用的是旧版模板结构，可以按以下步骤迁移：

1. **添加依赖**

   ```bash
   pnpm add @nexus/sub-app-runtime
   ```

2. **创建 `app.config.ts`**
   - 将 `routes/config.ts` 的路由配置迁移过来
   - 将 `layouts/SubAppLayout/menuConfig.tsx` 的菜单配置迁移到 `routes` 的 `meta` 中
   - 将 `auth/config.ts` 的认证配置迁移过来

3. **更新 `main.ts`**

   ```ts
   import { createSubApp } from '@nexus/sub-app-runtime';
   import config from './app.config';
   import './styles/index.scss';

   createSubApp(config);
   ```

4. **删除不再需要的文件**
   - `src/App.tsx`
   - `src/routes/index.tsx`
   - `src/layouts/SubAppLayout/`
   - `src/pages/Login/`（使用运行时内置登录页）
   - `src/auth/config.ts`
   - `src/store/app.ts`（应用状态由运行时管理）
   - `src/i18n/`（如果使用运行时的国际化配置）

## License

MIT
