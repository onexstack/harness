import { defineConfig } from '@nexus/sub-app-runtime';
import { DashboardOutlined, AppstoreOutlined } from '@ant-design/icons';
import { startMock } from './mock';

/**
 * __TITLE_CASE_NAME__ 应用配置
 *
 * 这是应用的核心配置文件，用于定义路由、菜单、认证等。
 * 运行时核心逻辑由 @nexus/sub-app-runtime 统一管理。
 */
const appConfig = defineConfig({
  // 应用名称（用于存储 key 等）
  name: '__NAME__',

  // 路由配置
  // 添加新页面只需在此数组中添加配置项
  routes: [
    { path: '/', redirect: '/dashboard', index: true },
    {
      path: 'dashboard',
      component: () => import('@/pages/Dashboard'),
      meta: { title: 'Dashboard', icon: DashboardOutlined },
    },
    {
      path: 'demo',
      component: () => import('@/pages/Demo'),
      meta: { title: 'Demo', icon: AppstoreOutlined },
    },
  ],

  // 认证配置
  // 根据实际后端接口修改以下配置
  auth: {
    // 认证提供者类型: 'ldap' | 'oidc' | 'custom'
    provider: 'ldap',

    // 存储方式
    storage: 'localStorage',

    // 存储 key 前缀（避免与其他应用冲突）
    storagePrefix: 'nexus___NAME__',

    // LDAP 配置
    ldap: {
      // 登录接口
      loginEndpoint: '/api/auth/login',
      // 获取用户信息接口
      userInfoEndpoint: '/api/auth/userinfo',
      // 登出接口（可选）
      logoutEndpoint: '/api/auth/logout',
      // Token 刷新接口（可选）
      refreshEndpoint: '/api/auth/refresh',
    },

    // 回调配置（可选）
    onLoginSuccess: (user) => {
      console.log('[Auth] Login success:', user.name);
    },
    onLogout: () => {
      console.log('[Auth] Logged out');
    },
  },

  // 主题配置（可选）
  theme: {
    primaryColor: '#1677ff',
    borderRadius: 6,
  },

  // 国际化配置（可选）
  i18n: {
    defaultLocale: 'zh-CN',
  },

  // API 配置
  // 用于 gen:api 命令生成 API 客户端和运行时的 API 调用
  api: {
    // OpenAPI 文档源（URL 或本地文件路径，用于 gen:api 命令）
    // openapi: 'https://api.example.com/openapi.json',
    // openapi: './openapi.json',

    // API 基础 URL（使用 process.env，Rsbuild 推荐方式）
    baseURL: process.env.PUBLIC_API_BASE_URL || '/api',

    // 请求超时时间（毫秒）
    timeout: 30000,

    // Token 和 401 处理自动从 auth.storagePrefix 推断，无需手动配置
    // 如需自定义，可配置以下字段：
    // getToken: () => localStorage.getItem('custom_token'),
    // onUnauthorized: () => { /* 自定义 401 处理 */ },
    // onError: (error) => { /* 全局错误处理 */ },
  },

  // Mock 启动函数（可选，开发环境自动生效）
  setupMock: startMock,
});

export default appConfig;
