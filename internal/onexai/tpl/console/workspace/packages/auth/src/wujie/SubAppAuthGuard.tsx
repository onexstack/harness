/**
 * SubAppAuthGuard - 子应用认证守卫
 *
 * 智能的认证守卫，自动适应微前端和独立运行两种模式
 */

import { type FC, type ReactNode } from 'react';
import { Navigate, useLocation } from 'react-router';
import { isInWujie } from './utils';
import { useWujieAuth } from './useWujieAuth';
import { useAuth } from '../hooks/useAuth';

/**
 * SubAppAuthGuard Props
 */
export interface SubAppAuthGuardProps {
  /** 子元素 */
  children: ReactNode;
  /** 未登录时重定向的路径（仅独立运行时生效） */
  loginPath?: string;
  /** 加载中显示的内容 */
  fallback?: ReactNode;
  /** 微前端模式下未认证时显示的内容 */
  wujieFallback?: ReactNode;
}

/**
 * SubAppAuthGuard 组件
 *
 * 智能认证守卫，根据运行环境自动选择认证策略：
 * - 微前端模式：使用主应用的认证状态
 * - 独立模式：使用本地 AuthProvider 的认证状态
 *
 * @example
 * ```tsx
 * // 子应用路由配置
 * <Route
 *   path="/"
 *   element={
 *     <SubAppAuthGuard
 *       loginPath="/login"
 *       wujieFallback={<div>Please login from main app</div>}
 *     >
 *       <MainLayout />
 *     </SubAppAuthGuard>
 *   }
 * >
 *   <Route path="dashboard" element={<Dashboard />} />
 * </Route>
 * ```
 */
export const SubAppAuthGuard: FC<SubAppAuthGuardProps> = ({
  children,
  loginPath = '/login',
  fallback = null,
  wujieFallback,
}) => {
  const location = useLocation();
  const inWujie = isInWujie();

  // 微前端模式
  if (inWujie) {
    return (
      <WujieAuthGuardInner fallback={fallback} wujieFallback={wujieFallback}>
        {children}
      </WujieAuthGuardInner>
    );
  }

  // 独立模式
  return (
    <StandaloneAuthGuardInner loginPath={loginPath} fallback={fallback} location={location}>
      {children}
    </StandaloneAuthGuardInner>
  );
};

/**
 * 微前端模式下的认证守卫内部组件
 */
const WujieAuthGuardInner: FC<{
  children: ReactNode;
  fallback: ReactNode;
  wujieFallback: ReactNode;
}> = ({ children, fallback, wujieFallback }) => {
  const { isAuthenticated, user } = useWujieAuth();

  // 等待认证状态
  if (user === null && !isAuthenticated) {
    // 可能还在加载中
    return <>{fallback}</>;
  }

  // 未认证
  if (!isAuthenticated) {
    if (wujieFallback) {
      return <>{wujieFallback}</>;
    }
    // 默认显示提示
    return (
      <div style={{ padding: 20, textAlign: 'center' }}>
        <p>Please login from the main application.</p>
      </div>
    );
  }

  return <>{children}</>;
};

/**
 * 独立模式下的认证守卫内部组件
 */
const StandaloneAuthGuardInner: FC<{
  children: ReactNode;
  loginPath: string;
  fallback: ReactNode;
  location: { pathname: string };
}> = ({ children, loginPath, fallback, location }) => {
  const { isAuthenticated, isLoading } = useAuth();

  // 加载中
  if (isLoading) {
    return <>{fallback}</>;
  }

  // 未登录
  if (!isAuthenticated) {
    return <Navigate to={loginPath} state={{ from: location.pathname }} replace />;
  }

  return <>{children}</>;
};

export default SubAppAuthGuard;
