/**
 * WujieAuthBridge - 主应用认证桥接组件
 *
 * 在主应用中使用，负责将认证状态同步给子应用
 */

import { type FC, type ReactNode, useEffect, useRef } from 'react';
import { useAuth } from '../hooks/useAuth';
import type { WujieAuthState } from '../types';

// Wujie bus 类型
interface WujieBus {
  $emit: (event: string, ...args: unknown[]) => void;
  $on: (event: string, callback: (...args: unknown[]) => void) => void;
  $off: (event: string, callback?: (...args: unknown[]) => void) => void;
}

/**
 * 获取 Wujie bus
 * 使用惰性加载避免在非主应用环境下报错
 */
function getWujieBus(): WujieBus | null {
  try {
    // 检查 window 上是否有 wujie
    const win = window as unknown as { __WUJIE?: { bus: WujieBus } };
    if (win.__WUJIE?.bus) {
      return win.__WUJIE.bus;
    }

    // 尝试从全局获取
    const globalWujie = (window as unknown as { wujie?: { bus: WujieBus } }).wujie;
    if (globalWujie?.bus) {
      return globalWujie.bus;
    }

    return null;
  } catch {
    return null;
  }
}

/**
 * WujieAuthBridge Props
 */
export interface WujieAuthBridgeProps {
  /** 子元素 */
  children: ReactNode;
  /** 自定义事件名称前缀 */
  eventPrefix?: string;
}

/**
 * WujieAuthBridge 组件
 *
 * 在主应用中包裹应用内容，自动同步认证状态给所有子应用
 *
 * @example
 * ```tsx
 * // 主应用 App.tsx
 * import { AuthProvider, WujieAuthBridge } from '@nexus/auth';
 *
 * function App() {
 *   return (
 *     <AuthProvider config={authConfig}>
 *       <WujieAuthBridge>
 *         <AppRoutes />
 *       </WujieAuthBridge>
 *     </AuthProvider>
 *   );
 * }
 * ```
 */
export const WujieAuthBridge: FC<WujieAuthBridgeProps> = ({ children, eventPrefix = 'auth' }) => {
  const { isAuthenticated, user, token } = useAuth();
  const prevStateRef = useRef<WujieAuthState | null>(null);

  useEffect(() => {
    const bus = getWujieBus();
    if (!bus) {
      // Wujie 未安装，跳过
      return;
    }

    const currentState: WujieAuthState = {
      isAuthenticated,
      user,
      token,
    };

    // 只有状态真正变化时才发送事件
    const prevState = prevStateRef.current;
    if (
      prevState &&
      prevState.isAuthenticated === currentState.isAuthenticated &&
      prevState.token === currentState.token &&
      JSON.stringify(prevState.user) === JSON.stringify(currentState.user)
    ) {
      return;
    }

    prevStateRef.current = currentState;

    // 向所有子应用广播认证状态变化
    bus.$emit(`${eventPrefix}:stateChange`, currentState);

    // 特定事件
    if (!prevState?.isAuthenticated && currentState.isAuthenticated) {
      bus.$emit(`${eventPrefix}:login`, { user, token });
    }

    if (prevState?.isAuthenticated && !currentState.isAuthenticated) {
      bus.$emit(`${eventPrefix}:logout`, null);
    }
  }, [isAuthenticated, user, token, eventPrefix]);

  return <>{children}</>;
};

/**
 * 获取要传递给子应用的认证 Props
 *
 * @example
 * ```tsx
 * // 主应用加载子应用时
 * import WujieReact from 'wujie-react';
 * import { useAuth, getAuthPropsForSubApp } from '@nexus/auth';
 *
 * function SubAppLoader({ appName, url }) {
 *   const { state } = useAuth();
 *   const authProps = getAuthPropsForSubApp(state);
 *
 *   return (
 *     <WujieReact
 *       name={appName}
 *       url={url}
 *       props={{
 *         ...authProps,
 *         // 其他 props
 *       }}
 *     />
 *   );
 * }
 * ```
 */
export function getAuthPropsForSubApp(state: {
  isAuthenticated: boolean;
  user: unknown;
  token: string | null;
}): { authState: WujieAuthState } {
  return {
    authState: {
      isAuthenticated: state.isAuthenticated,
      user: state.user as WujieAuthState['user'],
      token: state.token,
    },
  };
}

export default WujieAuthBridge;
