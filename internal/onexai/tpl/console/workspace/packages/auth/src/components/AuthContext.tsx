/**
 * Auth Context - React 认证上下文
 */

import { createContext, useContext } from 'react';
import type { AuthState, AuthResult, LoginCredentials } from '../types';
import type { AuthClient } from '../core/AuthClient';

/**
 * 认证上下文值
 */
export interface AuthContextValue {
  /** 当前认证状态 */
  state: AuthState;
  /** AuthClient 实例 */
  client: AuthClient;
  /** 使用凭据登录 */
  login: (credentials: LoginCredentials) => Promise<AuthResult>;
  /** OIDC 登录 */
  loginWithOidc: () => Promise<void>;
  /** 登出 */
  logout: () => Promise<void>;
  /** 刷新 Token */
  refreshToken: () => Promise<AuthResult>;
  /** 处理 OIDC 回调 */
  handleOidcCallback: () => Promise<AuthResult>;
}

/**
 * 认证上下文
 */
export const AuthContext = createContext<AuthContextValue | null>(null);

/**
 * 使用认证上下文
 */
export function useAuthContext(): AuthContextValue {
  const context = useContext(AuthContext);

  if (!context) {
    throw new Error(
      '[Auth] useAuthContext must be used within an AuthProvider. ' +
        'Make sure to wrap your app with <AuthProvider>.'
    );
  }

  return context;
}

/**
 * 安全地使用认证上下文（不抛出错误）
 */
export function useAuthContextSafe(): AuthContextValue | null {
  return useContext(AuthContext);
}
