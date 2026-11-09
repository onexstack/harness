/**
 * AuthProvider - 认证 Provider 组件
 */

import { type FC, useState, useEffect, useMemo, useCallback } from 'react';
import { AuthContext, type AuthContextValue } from './AuthContext';
import { AuthClient } from '../core/AuthClient';
import { isInWujie, getWujieProps, onWujieEvent } from '../wujie/utils';
import type {
  AuthProviderProps,
  AuthState,
  AuthResult,
  LoginCredentials,
  WujieAuthState,
} from '../types';

/**
 * 初始认证状态
 */
const INITIAL_STATE: AuthState = {
  isAuthenticated: false,
  isLoading: true,
  user: null,
  token: null,
  refreshToken: null,
  error: null,
};

/**
 * AuthProvider 组件
 *
 * 提供认证状态和方法给子组件
 *
 * @example
 * ```tsx
 * <AuthProvider config={authConfig}>
 *   <App />
 * </AuthProvider>
 * ```
 */
export const AuthProvider: FC<AuthProviderProps> = ({
  children,
  config,
  enableWujieBridge = true,
  loadingFallback = null,
}) => {
  // 创建 AuthClient 实例（只创建一次）
  const [client] = useState(() => new AuthClient(config));
  const [state, setState] = useState<AuthState>(INITIAL_STATE);
  const [initialized, setInitialized] = useState(false);

  // 初始化
  useEffect(() => {
    let isMounted = true;

    const initializeAuth = async () => {
      // 检查是否在微前端环境中
      if (enableWujieBridge && isInWujie()) {
        const props = getWujieProps<{ authState?: WujieAuthState }>();

        if (props?.authState) {
          // 使用主应用的认证状态
          const { authState } = props;
          setState({
            isAuthenticated: authState.isAuthenticated,
            isLoading: false,
            user: authState.user,
            token: authState.token,
            refreshToken: null,
            error: null,
          });
          setInitialized(true);
          return;
        }
      }

      // 独立运行时，初始化 AuthClient
      await client.initialize();

      if (isMounted) {
        setState(client.getState());
        setInitialized(true);
      }
    };

    // 订阅状态变化
    const unsubscribe = client.subscribe(newState => {
      if (isMounted) {
        setState(newState);
      }
    });

    initializeAuth();

    // 监听微前端认证状态变化
    let unsubscribeWujie: (() => void) | undefined;
    if (enableWujieBridge && isInWujie()) {
      unsubscribeWujie = onWujieEvent('auth:stateChange', (newState: unknown) => {
        if (isMounted && newState && typeof newState === 'object') {
          const authState = newState as WujieAuthState;
          setState(prev => ({
            ...prev,
            isAuthenticated: authState.isAuthenticated,
            user: authState.user,
            token: authState.token,
          }));
        }
      });
    }

    return () => {
      isMounted = false;
      unsubscribe();
      unsubscribeWujie?.();
    };
  }, [client, enableWujieBridge]);

  // 清理
  useEffect(() => {
    return () => {
      client.destroy();
    };
  }, [client]);

  // 登录方法
  const login = useCallback(
    async (credentials: LoginCredentials): Promise<AuthResult> => {
      return client.login(credentials);
    },
    [client]
  );

  // OIDC 登录
  const loginWithOidc = useCallback(async (): Promise<void> => {
    return client.loginWithOidc();
  }, [client]);

  // 登出方法
  const logout = useCallback(async (): Promise<void> => {
    return client.logout();
  }, [client]);

  // 刷新 Token
  const refreshToken = useCallback(async (): Promise<AuthResult> => {
    return client.refreshAccessToken();
  }, [client]);

  // 处理 OIDC 回调
  const handleOidcCallback = useCallback(async (): Promise<AuthResult> => {
    return client.handleOidcCallback();
  }, [client]);

  // Context 值
  const contextValue = useMemo<AuthContextValue>(
    () => ({
      state,
      client,
      login,
      loginWithOidc,
      logout,
      refreshToken,
      handleOidcCallback,
    }),
    [state, client, login, loginWithOidc, logout, refreshToken, handleOidcCallback]
  );

  // 显示加载状态
  if (!initialized && loadingFallback) {
    return <>{loadingFallback}</>;
  }

  return <AuthContext.Provider value={contextValue}>{children}</AuthContext.Provider>;
};

export default AuthProvider;
