import type { AuthConfig } from '@nexus/auth';
import { message, Modal } from 'antd';

/**
 * 认证配置
 *
 * 根据实际后端接口修改以下配置
 */
export const authConfig: AuthConfig = {
  // 认证提供者类型: 'ldap' | 'oidc' | 'custom'
  provider: 'ldap',

  // 存储方式
  storage: 'localStorage',

  // 存储 key 前缀（避免与其他应用冲突）
  storagePrefix: 'nexus___NAME__',

  // Token 刷新阈值（秒），在过期前多少秒刷新
  tokenRefreshThreshold: 300,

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
    // 请求超时时间（毫秒）
    timeout: 30000,
  },

  // OIDC 配置（如果使用 OIDC 认证，取消注释并配置）
  // oidc: {
  //   authority: 'https://sso.company.com',
  //   clientId: '__NAME__-client-id',
  //   redirectUri: `${window.location.origin}/auth/callback`,
  //   postLogoutRedirectUri: `${window.location.origin}/login`,
  //   scope: 'openid profile email',
  //   automaticSilentRenew: true,
  // },

  // 登录成功回调
  onLoginSuccess: (user, token) => {
    console.log('[Auth] Login success:', user.name, 'token:', token ? '***' : 'none');
  },

  // 登出回调
  onLogout: () => {
    console.log('[Auth] Logged out');
  },

  // 认证错误回调
  onAuthError: error => {
    console.error('[Auth] Error:', error);
    if (error.code === 'INVALID_CREDENTIALS') {
      message.error('用户名或密码错误');
    } else if (error.code === 'NETWORK_ERROR') {
      message.error('网络连接失败，请检查网络');
    } else {
      message.error(error.message || '认证失败');
    }
  },

  // 会话过期回调
  onSessionExpired: () => {
    Modal.confirm({
      title: '会话已过期',
      content: '您的登录状态已过期，是否重新登录？',
      okText: '重新登录',
      cancelText: '取消',
      onOk: () => {
        window.location.href = '/login';
      },
    });
  },
};
