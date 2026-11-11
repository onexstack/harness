/**
 * useWujieAuth - 子应用微前端认证 Hook
 *
 * 在子应用中使用，获取主应用传递的认证状态
 */

import { useState, useEffect, useCallback } from 'react';
import { isInWujie, getWujieProps, onWujieEvent, emitWujieEvent } from './utils';
import type { WujieAuthState, AuthUser } from '../types';

/**
 * useWujieAuth 返回值
 */
export interface UseWujieAuthReturn {
  /** 是否在微前端环境中 */
  isInWujie: boolean;
  /** 是否已认证 */
  isAuthenticated: boolean;
  /** 当前用户 */
  user: AuthUser | null;
  /** 当前 Token */
  token: string | null;
  /** 请求主应用登出 */
  requestLogout: () => void;
  /** 请求主应用刷新 Token */
  requestTokenRefresh: () => void;
}

/**
 * useWujieAuth Hook
 *
 * 在子应用中使用，获取和监听主应用的认证状态
 *
 * @example
 * ```tsx
 * // 子应用组件
 * function SubAppHeader() {
 *   const { isInWujie, isAuthenticated, user, requestLogout } = useWujieAuth();
 *
 *   if (!isInWujie) {
 *     // 独立运行时，使用本地认证
 *     return <LocalAuthHeader />;
 *   }
 *
 *   if (!isAuthenticated) {
 *     return <div>Please login from main app</div>;
 *   }
 *
 *   return (
 *     <div>
 *       <span>Welcome, {user?.name}</span>
 *       <button onClick={requestLogout}>Logout</button>
 *     </div>
 *   );
 * }
 * ```
 */
export function useWujieAuth(): UseWujieAuthReturn {
  const inWujie = isInWujie();

  const [authState, setAuthState] = useState<WujieAuthState>(() => {
    if (!inWujie) {
      return {
        isAuthenticated: false,
        user: null,
        token: null,
      };
    }

    // 从主应用 props 获取初始状态
    const props = getWujieProps<{ authState?: WujieAuthState }>();
    return (
      props?.authState || {
        isAuthenticated: false,
        user: null,
        token: null,
      }
    );
  });

  // 监听主应用认证状态变化
  useEffect(() => {
    if (!inWujie) return;

    const unsubscribe = onWujieEvent('auth:stateChange', (newState: unknown) => {
      if (newState && typeof newState === 'object') {
        setAuthState(newState as WujieAuthState);
      }
    });

    return unsubscribe;
  }, [inWujie]);

  // 请求主应用登出
  const requestLogout = useCallback(() => {
    if (inWujie) {
      emitWujieEvent('auth:requestLogout');
    }
  }, [inWujie]);

  // 请求主应用刷新 Token
  const requestTokenRefresh = useCallback(() => {
    if (inWujie) {
      emitWujieEvent('auth:requestTokenRefresh');
    }
  }, [inWujie]);

  return {
    isInWujie: inWujie,
    isAuthenticated: authState.isAuthenticated,
    user: authState.user,
    token: authState.token,
    requestLogout,
    requestTokenRefresh,
  };
}

export default useWujieAuth;
