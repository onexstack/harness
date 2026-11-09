# @nexus/auth

> Nexus 通用认证库 - 支持 LDAP/OIDC 认证，可用于主应用和独立子应用

## 目录

- [概述](#概述)
- [安装](#安装)
- [快速开始](#快速开始)
- [架构设计](#架构设计)
- [配置说明](#配置说明)
- [API 参考](#api-参考)
- [使用场景](#使用场景)
- [微前端集成](#微前端集成)
- [后端接口契约](#后端接口契约)
- [最佳实践](#最佳实践)
- [常见问题](#常见问题)

---

## 概述

`@nexus/auth` 是一个为 Nexus 微前端平台设计的通用认证库，提供：

- 🔐 **多种认证方式**：支持 LDAP（用户名密码）和 OIDC（单点登录）
- 🔄 **Token 管理**：自动刷新、过期检测、JWT 解析
- 🛡️ **路由保护**：AuthGuard、GuestGuard、PermissionGuard
- 👤 **权限控制**：基于角色和权限的细粒度访问控制
- 🔗 **微前端集成**：主子应用认证状态无缝同步
- 📦 **可复用组件**：开箱即用的 LoginPage、OidcCallback 组件

### 核心特性

| 特性           | 说明                                   |
| -------------- | -------------------------------------- |
| 统一认证       | 主应用和子应用使用同一套认证逻辑       |
| 双模式支持     | 子应用既可作为微前端运行，也可独立部署 |
| 状态同步       | 微前端模式下自动同步主应用认证状态     |
| Token 自动刷新 | 在 Token 即将过期时自动刷新            |
| 类型安全       | 完整的 TypeScript 类型支持             |

---

## 安装

```bash
# 在应用中添加依赖
pnpm add @nexus/auth
```

对于 Nexus Monorepo 内的应用，在 `package.json` 中添加：

```json
{
  "dependencies": {
    "@nexus/auth": "workspace:*"
  }
}
```

---

## 快速开始

### 1. 配置 AuthProvider

```tsx
// src/main.tsx
import { AuthProvider } from '@nexus/auth';
import type { AuthConfig } from '@nexus/auth';

const authConfig: AuthConfig = {
  provider: 'ldap',
  storage: 'localStorage',
  storagePrefix: 'myapp',
  ldap: {
    loginEndpoint: '/api/auth/login',
    userInfoEndpoint: '/api/auth/userinfo',
    logoutEndpoint: '/api/auth/logout',
    refreshEndpoint: '/api/auth/refresh',
  },
};

function App() {
  return (
    <AuthProvider config={authConfig}>
      <AppRoutes />
    </AuthProvider>
  );
}
```

### 2. 保护路由

```tsx
// src/routes/index.tsx
import { Routes, Route } from 'react-router';
import { AuthGuard, GuestGuard } from '@nexus/auth';

export function AppRoutes() {
  return (
    <Routes>
      {/* 登录页 - 已登录用户会被重定向 */}
      <Route
        path="/login"
        element={
          <GuestGuard>
            <LoginPage />
          </GuestGuard>
        }
      />

      {/* 受保护的路由 */}
      <Route
        path="/*"
        element={
          <AuthGuard loginPath="/login">
            <MainLayout />
          </AuthGuard>
        }
      />
    </Routes>
  );
}
```

### 3. 使用认证 Hooks

```tsx
import { useAuth, useUser, usePermission } from '@nexus/auth';

function Header() {
  const { logout, isAuthenticated } = useAuth();
  const user = useUser();
  const { hasRole } = usePermission();

  if (!isAuthenticated) return null;

  return (
    <header>
      <span>Welcome, {user?.name}</span>
      {hasRole('admin') && <Link to="/admin">Admin</Link>}
      <button onClick={logout}>Logout</button>
    </header>
  );
}
```

---

## 架构设计

### 整体架构

```
┌─────────────────────────────────────────────────────────────────────────┐
│                           @nexus/auth                                    │
├─────────────────────────────────────────────────────────────────────────┤
│                                                                          │
│   ┌──────────────────┐    ┌──────────────────┐    ┌─────────────────┐  │
│   │   LDAP Provider  │    │   OIDC Provider  │    │ Custom Provider │  │
│   │  (用户名密码登录) │    │   (SSO 单点登录)  │    │   (自定义认证)   │  │
│   └────────┬─────────┘    └────────┬─────────┘    └────────┬────────┘  │
│            │                       │                        │           │
│            └───────────────────────┼────────────────────────┘           │
│                                    │                                     │
│                          ┌─────────▼─────────┐                          │
│                          │    AuthClient     │                          │
│                          │    (认证核心)      │                          │
│                          └─────────┬─────────┘                          │
│                                    │                                     │
│            ┌───────────────────────┼───────────────────────┐            │
│            │                       │                       │            │
│   ┌────────▼────────┐    ┌────────▼────────┐    ┌─────────▼────────┐  │
│   │  TokenStorage   │    │   AuthContext   │    │  WujieBridge     │  │
│   │  (Token 存储)   │    │  (React 上下文)  │    │  (微前端桥接)     │  │
│   └─────────────────┘    └────────┬────────┘    └──────────────────┘  │
│                                    │                                     │
│                          ┌─────────▼─────────┐                          │
│                          │   React Hooks     │                          │
│                          │ useAuth, useUser  │                          │
│                          └─────────┬─────────┘                          │
│                                    │                                     │
│                          ┌─────────▼─────────┐                          │
│                          │    Components     │                          │
│                          │ AuthGuard, Login  │                          │
│                          └───────────────────┘                          │
└─────────────────────────────────────────────────────────────────────────┘
```

### 核心模块说明

| 模块             | 说明                                                  |
| ---------------- | ----------------------------------------------------- |
| **AuthClient**   | 认证核心引擎，管理认证状态、Token 刷新、事件分发      |
| **AuthProvider** | 认证提供者抽象层，支持 LDAP/OIDC/自定义               |
| **TokenStorage** | Token 存储层，支持 localStorage/sessionStorage/memory |
| **AuthContext**  | React Context，提供认证状态给子组件                   |
| **WujieBridge**  | 微前端认证桥接，实现主子应用状态同步                  |

### 认证流程

#### LDAP 认证流程

```
┌──────────┐     ┌──────────┐     ┌──────────┐     ┌──────────┐
│   用户    │     │   前端    │     │   后端    │     │   LDAP   │
└────┬─────┘     └────┬─────┘     └────┬─────┘     └────┬─────┘
     │                │                │                │
     │  输入账号密码   │                │                │
     ├───────────────>│                │                │
     │                │                │                │
     │                │  POST /login   │                │
     │                ├───────────────>│                │
     │                │                │                │
     │                │                │  LDAP 验证     │
     │                │                ├───────────────>│
     │                │                │                │
     │                │                │  验证结果      │
     │                │                │<───────────────┤
     │                │                │                │
     │                │  JWT Token     │                │
     │                │<───────────────┤                │
     │                │                │                │
     │                │ 存储 Token     │                │
     │                │ 获取用户信息    │                │
     │                ├───────────────>│                │
     │                │                │                │
     │   登录成功      │                │                │
     │<───────────────┤                │                │
     │                │                │                │
```

#### OIDC 认证流程

```
┌──────────┐     ┌──────────┐     ┌──────────┐
│   用户    │     │   前端    │     │ OIDC 提供商│
└────┬─────┘     └────┬─────┘     └────┬─────┘
     │                │                │
     │  点击 SSO 登录  │                │
     ├───────────────>│                │
     │                │                │
     │                │  重定向到授权页  │
     │                ├───────────────>│
     │                │                │
     │  用户授权       │                │
     ├────────────────────────────────>│
     │                │                │
     │                │  回调带 code   │
     │                │<───────────────┤
     │                │                │
     │                │  code 换 token │
     │                ├───────────────>│
     │                │                │
     │                │  返回 tokens   │
     │                │<───────────────┤
     │                │                │
     │   登录成功      │                │
     │<───────────────┤                │
     │                │                │
```

---

## 配置说明

### AuthConfig 完整配置

```typescript
interface AuthConfig {
  /** 认证提供者类型 */
  provider: 'ldap' | 'oidc' | 'custom';

  /** 存储方式，默认 'localStorage' */
  storage?: 'localStorage' | 'sessionStorage' | 'memory';

  /** 存储 key 前缀，默认 'nexus_auth' */
  storagePrefix?: string;

  /** Token 刷新阈值（秒），默认 300（5分钟） */
  tokenRefreshThreshold?: number;

  /** LDAP 配置 */
  ldap?: LdapConfig;

  /** OIDC 配置 */
  oidc?: OidcConfig;

  /** 自定义认证处理器 */
  customProvider?: AuthProviderInterface;

  /** 登录成功回调 */
  onLoginSuccess?: (user: AuthUser, token: string) => void;

  /** 登出回调 */
  onLogout?: () => void;

  /** Token 刷新成功回调 */
  onTokenRefresh?: (token: string) => void;

  /** 认证错误回调 */
  onAuthError?: (error: AuthError) => void;

  /** 会话过期回调 */
  onSessionExpired?: () => void;
}
```

### LDAP 配置

```typescript
interface LdapConfig {
  /** 登录 API 端点 */
  loginEndpoint: string;

  /** 获取用户信息端点 */
  userInfoEndpoint: string;

  /** 登出端点（可选） */
  logoutEndpoint?: string;

  /** Token 刷新端点（可选） */
  refreshEndpoint?: string;

  /** 请求超时时间（毫秒），默认 30000 */
  timeout?: number;

  /** 自定义请求头 */
  headers?: Record<string, string>;
}
```

### OIDC 配置

```typescript
interface OidcConfig {
  /** OIDC 提供商 Authority URL */
  authority: string;

  /** 客户端 ID */
  clientId: string;

  /** 客户端密钥（机密客户端使用） */
  clientSecret?: string;

  /** 授权回调 URI */
  redirectUri: string;

  /** 登出后重定向 URI */
  postLogoutRedirectUri?: string;

  /** 静默刷新 URI */
  silentRedirectUri?: string;

  /** 请求的 scope，默认 'openid profile email' */
  scope?: string;

  /** 响应类型，默认 'code' */
  responseType?: 'code' | 'token' | 'id_token';

  /** 是否自动静默刷新 Token，默认 true */
  automaticSilentRenew?: boolean;

  /** 额外的授权参数 */
  extraQueryParams?: Record<string, string>;
}
```

### 配置示例

#### 仅 LDAP 认证

```typescript
const authConfig: AuthConfig = {
  provider: 'ldap',
  storage: 'localStorage',
  storagePrefix: 'myapp',
  tokenRefreshThreshold: 300,
  ldap: {
    loginEndpoint: '/api/auth/login',
    userInfoEndpoint: '/api/auth/userinfo',
    logoutEndpoint: '/api/auth/logout',
    refreshEndpoint: '/api/auth/refresh',
    timeout: 30000,
  },
  onLoginSuccess: user => {
    console.log('User logged in:', user.name);
  },
  onSessionExpired: () => {
    message.warning('Session expired, please login again');
  },
};
```

#### 仅 OIDC 认证

```typescript
const authConfig: AuthConfig = {
  provider: 'oidc',
  storage: 'localStorage',
  oidc: {
    authority: 'https://sso.company.com',
    clientId: 'my-app-client-id',
    redirectUri: `${window.location.origin}/auth/callback`,
    postLogoutRedirectUri: `${window.location.origin}/login`,
    scope: 'openid profile email roles',
    automaticSilentRenew: true,
  },
};
```

#### 同时支持 LDAP 和 OIDC

```typescript
const authConfig: AuthConfig = {
  provider: 'ldap', // 主要认证方式
  ldap: {
    loginEndpoint: '/api/auth/login',
    userInfoEndpoint: '/api/auth/userinfo',
  },
  oidc: {
    authority: 'https://sso.company.com',
    clientId: 'my-app-client-id',
    redirectUri: `${window.location.origin}/auth/callback`,
  },
};

// 在 LoginPage 中同时显示两种登录方式
<LoginPage
  showLdapLogin={true}
  showOidcLogin={true}
  oidcButtonText="企业 SSO 登录"
/>
```

---

## API 参考

### Hooks

#### useAuth

获取认证状态和方法。

```typescript
function useAuth(): UseAuthReturn;

interface UseAuthReturn {
  /** 是否已认证 */
  isAuthenticated: boolean;
  /** 是否正在加载 */
  isLoading: boolean;
  /** 当前用户信息 */
  user: AuthUser | null;
  /** 当前 Token */
  token: string | null;
  /** 认证错误 */
  error: AuthError | null;
  /** 使用用户名密码登录 */
  login: (username: string, password: string, remember?: boolean) => Promise<AuthResult>;
  /** 使用凭据登录 */
  loginWithCredentials: (credentials: LoginCredentials) => Promise<AuthResult>;
  /** OIDC 登录 */
  loginWithOidc: () => Promise<void>;
  /** 登出 */
  logout: () => Promise<void>;
  /** 刷新 Token */
  refreshToken: () => Promise<AuthResult>;
  /** 处理 OIDC 回调 */
  handleOidcCallback: () => Promise<AuthResult>;
}
```

**示例：**

```tsx
function LoginForm() {
  const { login, isLoading, error } = useAuth();

  const handleSubmit = async values => {
    const result = await login(values.username, values.password);
    if (result.success) {
      navigate('/dashboard');
    }
  };

  return (
    <Form onFinish={handleSubmit}>
      {error && <Alert message={error.message} type="error" />}
      <Form.Item name="username">
        <Input placeholder="Username" />
      </Form.Item>
      <Form.Item name="password">
        <Input.Password placeholder="Password" />
      </Form.Item>
      <Button type="primary" htmlType="submit" loading={isLoading}>
        Login
      </Button>
    </Form>
  );
}
```

#### useUser

获取当前用户信息。

```typescript
function useUser(): AuthUser | null;
function useUserSafe(): AuthUser | null; // 不在 AuthProvider 内也不报错
function useRequiredUser(): AuthUser; // 未登录时抛出错误

interface AuthUser {
  id: string;
  username: string;
  email: string;
  name: string;
  avatar?: string;
  roles: string[];
  permissions?: string[];
  metadata?: Record<string, unknown>;
}
```

**示例：**

```tsx
function UserProfile() {
  const user = useUser();

  if (!user) return <div>Please login</div>;

  return (
    <div>
      <Avatar src={user.avatar} />
      <h2>{user.name}</h2>
      <p>{user.email}</p>
      <p>Roles: {user.roles.join(', ')}</p>
    </div>
  );
}
```

#### usePermission

权限检查。

```typescript
function usePermission(): UsePermissionReturn;

interface UsePermissionReturn {
  /** 当前用户角色列表 */
  roles: string[];
  /** 当前用户权限列表 */
  permissions: string[];
  /** 检查是否拥有指定角色（满足其一即可） */
  hasRole: (role: string | string[]) => boolean;
  /** 检查是否拥有所有指定角色 */
  hasAllRoles: (roles: string[]) => boolean;
  /** 检查是否拥有指定权限（满足其一即可） */
  hasPermission: (permission: string | string[]) => boolean;
  /** 检查是否拥有所有指定权限 */
  hasAllPermissions: (permissions: string[]) => boolean;
  /** 是否是管理员 */
  isAdmin: boolean;
}
```

**示例：**

```tsx
function AdminPanel() {
  const { hasRole, hasPermission, isAdmin } = usePermission();

  if (!isAdmin && !hasRole('moderator')) {
    return <div>Access Denied</div>;
  }

  return (
    <div>
      <h1>Admin Panel</h1>
      {hasPermission('users:write') && <UserEditor />}
      {hasPermission('settings:write') && <SettingsEditor />}
    </div>
  );
}
```

#### useToken

Token 相关操作。

```typescript
function useToken(): UseTokenReturn;

interface UseTokenReturn {
  /** 当前 Access Token */
  token: string | null;
  /** 当前 Refresh Token */
  refreshToken: string | null;
  /** Token 是否有效 */
  isValid: boolean;
  /** Token 是否已过期 */
  isExpired: boolean;
  /** Token 剩余有效时间（秒） */
  remainingTime: number;
  /** Token 的 JWT Payload */
  payload: JwtPayload | null;
  /** 刷新 Token */
  refresh: () => Promise<void>;
  /** 获取 Authorization Header */
  getAuthHeader: () => string | null;
}
```

**示例：**

```tsx
function ApiClient() {
  const { getAuthHeader, isValid, refresh } = useToken();

  const fetchData = async () => {
    if (!isValid) {
      await refresh();
    }

    const response = await fetch('/api/data', {
      headers: {
        Authorization: getAuthHeader() || '',
      },
    });

    return response.json();
  };
}
```

### Components

#### AuthProvider

认证上下文提供者。

```tsx
interface AuthProviderProps {
  children: ReactNode;
  config: AuthConfig;
  /** 是否启用微前端认证桥接，默认 true */
  enableWujieBridge?: boolean;
  /** 初始加载时显示的内容 */
  loadingFallback?: ReactNode;
}

<AuthProvider config={authConfig}>
  <App />
</AuthProvider>;
```

#### AuthGuard

登录保护守卫。

```tsx
interface AuthGuardProps {
  children: ReactNode;
  /** 未登录时重定向的路径，默认 '/login' */
  loginPath?: string;
  /** 加载中显示的内容 */
  fallback?: ReactNode;
  /** 需要的角色（满足其一即可） */
  requiredRoles?: string[];
  /** 需要的权限（满足其一即可） */
  requiredPermissions?: string[];
  /** 权限不足时显示的内容 */
  forbiddenFallback?: ReactNode;
  /** 权限不足时重定向的路径，默认 '/403' */
  forbiddenPath?: string;
}
```

**示例：**

```tsx
// 基本保护
<AuthGuard>
  <Dashboard />
</AuthGuard>

// 需要特定角色
<AuthGuard requiredRoles={['admin', 'manager']}>
  <AdminPanel />
</AuthGuard>

// 需要特定权限
<AuthGuard requiredPermissions={['users:read']}>
  <UserList />
</AuthGuard>

// 自定义加载和权限不足显示
<AuthGuard
  fallback={<Loading />}
  requiredRoles={['admin']}
  forbiddenFallback={<div>No permission</div>}
>
  <AdminPage />
</AuthGuard>
```

#### GuestGuard

游客保护守卫（已登录则重定向）。

```tsx
interface GuestGuardProps {
  children: ReactNode;
  /** 已登录时重定向的路径，默认 '/' */
  redirectTo?: string;
}

<Route
  path="/login"
  element={
    <GuestGuard redirectTo="/dashboard">
      <LoginPage />
    </GuestGuard>
  }
/>;
```

#### PermissionGuard

权限守卫组件。

```tsx
interface PermissionGuardProps {
  children: ReactNode;
  /** 需要的角色（满足其一即可） */
  roles?: string | string[];
  /** 需要所有指定角色 */
  allRoles?: string[];
  /** 需要的权限（满足其一即可） */
  permissions?: string | string[];
  /** 需要所有指定权限 */
  allPermissions?: string[];
  /** 权限不足时显示的内容 */
  fallback?: ReactNode;
  /** 是否反转逻辑（没有权限时才显示） */
  reverse?: boolean;
}
```

**示例：**

```tsx
// 需要 admin 角色
<PermissionGuard roles="admin">
  <DeleteButton />
</PermissionGuard>

// 需要任意一个角色
<PermissionGuard roles={['admin', 'moderator']}>
  <ModerateButton />
</PermissionGuard>

// 需要所有权限
<PermissionGuard allPermissions={['users:read', 'users:write']}>
  <UserEditor />
</PermissionGuard>

// 带降级内容
<PermissionGuard roles="admin" fallback={<span>View Only</span>}>
  <EditButton />
</PermissionGuard>

// 反转逻辑 - 非管理员才显示
<PermissionGuard roles="admin" reverse>
  <span>Contact admin for more features</span>
</PermissionGuard>
```

#### LoginPage

可复用的登录页面组件。

```tsx
interface LoginPageProps {
  /** 页面标题 */
  title?: string;
  /** 副标题 */
  subtitle?: string;
  /** Logo 元素 */
  logo?: ReactNode;
  /** 是否显示 LDAP 登录表单，默认 true */
  showLdapLogin?: boolean;
  /** 是否显示 OIDC 登录按钮 */
  showOidcLogin?: boolean;
  /** OIDC 按钮文字 */
  oidcButtonText?: string;
  /** OIDC 按钮图标 */
  oidcButtonIcon?: ReactNode;
  /** 登录成功回调 */
  onSuccess?: (user: AuthUser) => void;
  /** 登录失败回调 */
  onError?: (error: AuthError) => void;
  /** 自定义背景内容 */
  backgroundContent?: ReactNode;
  /** 底部额外内容 */
  footer?: ReactNode;
  /** 自定义类名 */
  className?: string;
}
```

**示例：**

```tsx
<LoginPage
  title="Welcome to MyApp"
  subtitle="Sign in to continue"
  logo={<img src="/logo.png" alt="Logo" />}
  showLdapLogin={true}
  showOidcLogin={true}
  oidcButtonText="Sign in with SSO"
  onSuccess={user => {
    message.success(`Welcome, ${user.name}!`);
    navigate('/dashboard');
  }}
  footer={
    <div>
      <a href="/forgot-password">Forgot password?</a>
    </div>
  }
/>
```

#### OidcCallback

OIDC 回调页面组件。

```tsx
interface OidcCallbackProps {
  /** 成功后跳转的路径，默认 '/' */
  successRedirect?: string;
  /** 失败后跳转的路径，默认 '/login' */
  errorRedirect?: string;
  /** 加载中显示的文字 */
  loadingText?: string;
  /** 自定义成功回调 */
  onSuccess?: () => void;
  /** 自定义失败回调 */
  onError?: (error: AuthError) => void;
}

// 在路由中使用
<Route path="/auth/callback" element={<OidcCallback />} />;
```

---

## 使用场景

### 场景一：主应用配置

主应用作为微前端基座，需要管理全局认证状态并同步给子应用。

```tsx
// apps/main/src/main.tsx
import { AuthProvider, WujieAuthBridge } from '@nexus/auth';

const authConfig: AuthConfig = {
  provider: 'ldap',
  ldap: {
    loginEndpoint: '/api/auth/login',
    userInfoEndpoint: '/api/auth/userinfo',
    logoutEndpoint: '/api/auth/logout',
    refreshEndpoint: '/api/auth/refresh',
  },
  oidc: {
    authority: 'https://sso.company.com',
    clientId: 'nexus-main',
    redirectUri: `${window.location.origin}/auth/callback`,
  },
  onSessionExpired: () => {
    message.warning('Session expired');
    window.location.href = '/login';
  },
};

function App() {
  return (
    <AuthProvider config={authConfig}>
      {/* WujieAuthBridge 负责同步认证状态给子应用 */}
      <WujieAuthBridge>
        <AppRoutes />
      </WujieAuthBridge>
    </AuthProvider>
  );
}
```

### 场景二：子应用配置（支持独立运行）

子应用既可以作为微前端嵌入主应用，也可以独立部署运行。

```tsx
// apps/sub-app/src/main.tsx
import { AuthProvider, SubAppAuthGuard } from '@nexus/auth';

// 子应用的认证配置（独立运行时使用）
const authConfig: AuthConfig = {
  provider: 'ldap',
  storagePrefix: 'subapp', // 独立的存储前缀
  ldap: {
    loginEndpoint: '/api/auth/login',
    userInfoEndpoint: '/api/auth/userinfo',
  },
};

function App() {
  return (
    <AuthProvider config={authConfig} enableWujieBridge={true}>
      {/* SubAppAuthGuard 自动适应微前端和独立两种模式 */}
      <SubAppAuthGuard loginPath="/login" wujieFallback={<div>Please login from main app</div>}>
        <AppRoutes />
      </SubAppAuthGuard>
    </AuthProvider>
  );
}
```

### 场景三：仅 OIDC 认证

```tsx
const authConfig: AuthConfig = {
  provider: 'oidc',
  oidc: {
    authority: 'https://auth.company.com/realms/mycompany',
    clientId: 'my-app',
    redirectUri: `${window.location.origin}/auth/callback`,
    postLogoutRedirectUri: `${window.location.origin}`,
    scope: 'openid profile email offline_access',
    automaticSilentRenew: true,
  },
};

// 路由配置
<Routes>
  <Route path="/auth/callback" element={<OidcCallback />} />
  <Route
    path="/login"
    element={
      <GuestGuard>
        <LoginPage showLdapLogin={false} showOidcLogin={true} />
      </GuestGuard>
    }
  />
  {/* ... */}
</Routes>;
```

### 场景四：基于角色的访问控制

```tsx
function AppRoutes() {
  return (
    <Routes>
      {/* 所有已登录用户可访问 */}
      <Route
        path="/"
        element={
          <AuthGuard>
            <MainLayout />
          </AuthGuard>
        }
      >
        <Route index element={<Dashboard />} />

        {/* 仅管理员可访问 */}
        <Route
          path="admin/*"
          element={
            <AuthGuard requiredRoles={['admin']}>
              <AdminRoutes />
            </AuthGuard>
          }
        />

        {/* 管理员或编辑者可访问 */}
        <Route
          path="content/*"
          element={
            <AuthGuard requiredRoles={['admin', 'editor']}>
              <ContentRoutes />
            </AuthGuard>
          }
        />

        {/* 需要特定权限 */}
        <Route
          path="reports/*"
          element={
            <AuthGuard requiredPermissions={['reports:view']}>
              <ReportsRoutes />
            </AuthGuard>
          }
        />
      </Route>
    </Routes>
  );
}
```

---

## 微前端集成

### 主应用配置

```tsx
// apps/main/src/main.tsx
import { AuthProvider, WujieAuthBridge } from '@nexus/auth';

function App() {
  return (
    <AuthProvider config={authConfig}>
      <WujieAuthBridge>
        <AppRoutes />
      </WujieAuthBridge>
    </AuthProvider>
  );
}
```

### 加载子应用时传递认证状态

```tsx
// apps/main/src/components/SubAppLoader.tsx
import WujieReact from 'wujie-react';
import { useAuth, getAuthPropsForSubApp } from '@nexus/auth';

interface SubAppLoaderProps {
  appName: string;
  url: string;
}

export function SubAppLoader({ appName, url }: SubAppLoaderProps) {
  const { state } = useAuth();

  // 获取要传递给子应用的认证 props
  const authProps = getAuthPropsForSubApp(state);

  return (
    <WujieReact
      name={appName}
      url={url}
      sync={true}
      props={{
        ...authProps,
        // 其他 props
      }}
    />
  );
}
```

### 子应用接收认证状态

```tsx
// apps/sub-app/src/main.tsx
import { AuthProvider } from '@nexus/auth';

function App() {
  return (
    // enableWujieBridge 会自动检测是否在微前端环境中
    // 如果是，则使用主应用传递的认证状态
    <AuthProvider config={authConfig} enableWujieBridge={true}>
      <AppRoutes />
    </AuthProvider>
  );
}
```

### 子应用中使用 useWujieAuth

```tsx
import { useWujieAuth } from '@nexus/auth';

function SubAppHeader() {
  const { isInWujie, isAuthenticated, user, requestLogout } = useWujieAuth();

  if (isInWujie) {
    // 在微前端环境中，使用主应用的认证状态
    return (
      <header>
        <span>Welcome, {user?.name}</span>
        <button onClick={requestLogout}>Logout</button>
      </header>
    );
  }

  // 独立运行时，使用本地认证
  return <LocalAuthHeader />;
}
```

---

## 后端接口契约

### LDAP 认证接口

#### POST /api/auth/login

登录接口。

**Request:**

```json
{
  "username": "string",
  "password": "string"
}
```

**Response (200):**

```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "refreshToken": "eyJhbGciOiJIUzI1NiIs...",
  "expiresIn": 3600
}
```

**Response (401):**

```json
{
  "code": "INVALID_CREDENTIALS",
  "message": "Username or password is incorrect"
}
```

#### GET /api/auth/userinfo

获取用户信息。

**Request Headers:**

```
Authorization: Bearer <token>
```

**Response (200):**

```json
{
  "id": "user-123",
  "username": "john.doe",
  "email": "john.doe@company.com",
  "name": "John Doe",
  "avatar": "https://example.com/avatar.jpg",
  "roles": ["user", "editor"],
  "permissions": ["posts:read", "posts:write"]
}
```

#### POST /api/auth/logout

登出接口。

**Request Headers:**

```
Authorization: Bearer <token>
```

**Response:** 204 No Content

#### POST /api/auth/refresh

刷新 Token。

**Request:**

```json
{
  "refreshToken": "eyJhbGciOiJIUzI1NiIs..."
}
```

**Response (200):**

```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "refreshToken": "eyJhbGciOiJIUzI1NiIs...",
  "expiresIn": 3600
}
```

### JWT Token 结构

推荐的 JWT Payload 结构：

```json
{
  "sub": "user-123",
  "username": "john.doe",
  "email": "john.doe@company.com",
  "name": "John Doe",
  "roles": ["user", "editor"],
  "permissions": ["posts:read", "posts:write"],
  "iat": 1703500000,
  "exp": 1703503600
}
```

---

## 最佳实践

### 1. Token 存储策略

```typescript
// 敏感应用使用 sessionStorage（关闭浏览器后清除）
const authConfig: AuthConfig = {
  storage: 'sessionStorage',
  // ...
};

// 需要记住登录状态使用 localStorage
const authConfig: AuthConfig = {
  storage: 'localStorage',
  // ...
};

// SSR 或特殊场景使用 memory
const authConfig: AuthConfig = {
  storage: 'memory',
  // ...
};
```

### 2. 错误处理

```typescript
const authConfig: AuthConfig = {
  // ...
  onAuthError: error => {
    if (error.code === 'INVALID_CREDENTIALS') {
      message.error('用户名或密码错误');
    } else if (error.code === 'NETWORK_ERROR') {
      message.error('网络错误，请检查网络连接');
    } else {
      message.error(error.message);
    }
  },
  onSessionExpired: () => {
    Modal.confirm({
      title: '会话已过期',
      content: '您的登录状态已过期，请重新登录',
      okText: '重新登录',
      onOk: () => {
        window.location.href = '/login';
      },
    });
  },
};
```

### 3. API 请求拦截

```typescript
import { useToken } from '@nexus/auth';

// 创建 axios 实例
const api = axios.create({
  baseURL: '/api',
});

// 请求拦截器
api.interceptors.request.use(config => {
  const token = localStorage.getItem('nexus_auth_access_token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

// 响应拦截器 - 处理 401
api.interceptors.response.use(
  response => response,
  async error => {
    if (error.response?.status === 401) {
      // Token 过期，尝试刷新或跳转登录
      window.location.href = '/login';
    }
    return Promise.reject(error);
  }
);
```

### 4. 权限粒度设计

```typescript
// 推荐的权限命名规范：resource:action
const permissions = [
  'users:read',      // 查看用户
  'users:write',     // 创建/编辑用户
  'users:delete',    // 删除用户
  'posts:read',
  'posts:write',
  'posts:publish',
  'settings:read',
  'settings:write',
];

// 在组件中使用
<PermissionGuard permissions="users:write">
  <CreateUserButton />
</PermissionGuard>

<PermissionGuard allPermissions={['posts:write', 'posts:publish']}>
  <PublishButton />
</PermissionGuard>
```

---

## 常见问题

### Q: 如何自定义登录页面样式？

A: 有两种方式：

1. 使用 `LoginPage` 组件的 props 自定义：

```tsx
<LoginPage
  className="my-login-page"
  backgroundContent={<MyCustomBackground />}
  logo={<MyLogo />}
  footer={<MyFooter />}
/>
```

2. 完全自定义登录页面，使用 `useAuth` Hook：

```tsx
import { useAuth } from '@nexus/auth';

function CustomLoginPage() {
  const { login, loginWithOidc, isLoading, error } = useAuth();

  const handleSubmit = async e => {
    e.preventDefault();
    const result = await login(username, password);
    if (result.success) {
      navigate('/');
    }
  };

  return <form onSubmit={handleSubmit}>{/* 自定义 UI */}</form>;
}
```

### Q: 如何在非 React 组件中获取认证状态？

A: 使用 `AuthClient` 直接操作：

```typescript
import { createAuthClient } from '@nexus/auth';

const authClient = createAuthClient(authConfig);

// 获取状态
const state = authClient.getState();
const token = authClient.getToken();
const user = authClient.getUser();

// 订阅变化
const unsubscribe = authClient.subscribe(state => {
  console.log('Auth state changed:', state);
});
```

### Q: 如何实现"记住我"功能？

A: 配置不同的存储策略：

```typescript
const handleLogin = async values => {
  // 根据用户选择设置存储方式
  const config = {
    ...baseConfig,
    storage: values.remember ? 'localStorage' : 'sessionStorage',
  };

  // 重新初始化 AuthClient 或使用配置
};
```

### Q: 子应用独立运行时如何测试？

A: 子应用配置了 `enableWujieBridge={true}` 后会自动检测运行环境：

- 在微前端环境（Wujie）中：使用主应用的认证状态
- 独立运行时：使用本地 AuthProvider 的认证逻辑

只需确保子应用配置了完整的 `AuthConfig`，独立运行时就能正常登录。

### Q: 如何调试认证问题？

A: 使用 AuthClient 的事件监听：

```typescript
const authConfig: AuthConfig = {
  // ...
  onLoginSuccess: (user, token) => {
    console.log('[Auth] Login success:', user);
  },
  onLogout: () => {
    console.log('[Auth] Logged out');
  },
  onTokenRefresh: token => {
    console.log('[Auth] Token refreshed');
  },
  onAuthError: error => {
    console.error('[Auth] Error:', error);
  },
  onSessionExpired: () => {
    console.warn('[Auth] Session expired');
  },
};
```

---

## 更新日志

### v1.0.0

- 初始版本
- 支持 LDAP 和 OIDC 认证
- 提供 AuthGuard、GuestGuard、PermissionGuard 组件
- 支持微前端认证状态同步
- 提供可复用的 LoginPage 组件

---

## 贡献指南

1. Fork 本仓库
2. 创建功能分支 (`git checkout -b feature/amazing-feature`)
3. 提交更改 (`git commit -m 'feat: add amazing feature'`)
4. 推送分支 (`git push origin feature/amazing-feature`)
5. 创建 Pull Request

---

## License

MIT
