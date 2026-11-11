/**
 * useAuth Hook - 获取认证状态和方法
 */

import { useCallback } from 'react';
import { useAuthContext } from '../components/AuthContext';
import type {
  AuthResult,
  LoginCredentials,
  AuthUser,
  AuthError,
  PasswordCredentials,
} from '../types';

/**
 * useAuth 返回值
 */
export interface UseAuthReturn {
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

/**
 * useAuth Hook
 *
 * 获取当前认证状态和认证方法
 *
 * @example
 * ```tsx
 * function MyComponent() {
 *   const { isAuthenticated, user, login, logout } = useAuth();
 *
 *   if (!isAuthenticated) {
 *     return <LoginForm onLogin={login} />;
 *   }
 *
 *   return (
 *     <div>
 *       <p>Welcome, {user?.name}</p>
 *       <button onClick={logout}>Logout</button>
 *     </div>
 *   );
 * }
 * ```
 */
export function useAuth(): UseAuthReturn {
  const {
    state,
    login: contextLogin,
    loginWithOidc,
    logout,
    refreshToken,
    handleOidcCallback,
  } = useAuthContext();

  // 简化的登录方法
  const login = useCallback(
    async (username: string, password: string, remember?: boolean): Promise<AuthResult> => {
      const credentials: PasswordCredentials = {
        type: 'password',
        username,
        password,
        remember,
      };
      return contextLogin(credentials);
    },
    [contextLogin]
  );

  return {
    isAuthenticated: state.isAuthenticated,
    isLoading: state.isLoading,
    user: state.user,
    token: state.token,
    error: state.error,
    login,
    loginWithCredentials: contextLogin,
    loginWithOidc,
    logout,
    refreshToken,
    handleOidcCallback,
  };
}

export default useAuth;
