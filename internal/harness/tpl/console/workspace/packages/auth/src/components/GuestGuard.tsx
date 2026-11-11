/**
 * GuestGuard - 游客路由守卫组件
 */

import { type FC } from 'react';
import { Navigate, useLocation } from 'react-router';
import { useAuth } from '../hooks/useAuth';
import type { GuestGuardProps } from '../types';

/**
 * GuestGuard 组件
 *
 * 保护只允许未登录用户访问的路由（如登录页）
 * 已登录时自动重定向
 *
 * @example
 * ```tsx
 * <Route
 *   path="/login"
 *   element={
 *     <GuestGuard>
 *       <LoginPage />
 *     </GuestGuard>
 *   }
 * />
 * ```
 */
export const GuestGuard: FC<GuestGuardProps> = ({ children, redirectTo = '/' }) => {
  const { isAuthenticated, isLoading } = useAuth();
  const location = useLocation();

  // 加载中，不做任何操作
  if (isLoading) {
    return null;
  }

  // 已登录，重定向
  if (isAuthenticated) {
    // 优先使用 location state 中保存的来源路径
    const from = (location.state as { from?: string })?.from || redirectTo;
    return <Navigate to={from} replace />;
  }

  return <>{children}</>;
};

export default GuestGuard;
