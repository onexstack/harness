/**
 * AuthGuard - 认证路由守卫组件
 */

import { type FC } from 'react';
import { Navigate, useLocation } from 'react-router';
import { useAuth } from '../hooks/useAuth';
import { usePermission } from '../hooks/usePermission';
import type { AuthGuardProps } from '../types';

/**
 * AuthGuard 组件
 *
 * 保护需要登录的路由，未登录时重定向到登录页
 * 支持角色和权限检查
 *
 * @example
 * ```tsx
 * // 基本用法 - 仅要求登录
 * <Route
 *   path="/dashboard"
 *   element={
 *     <AuthGuard>
 *       <DashboardPage />
 *     </AuthGuard>
 *   }
 * />
 *
 * // 要求特定角色
 * <Route
 *   path="/admin"
 *   element={
 *     <AuthGuard requiredRoles={['admin']}>
 *       <AdminPage />
 *     </AuthGuard>
 *   }
 * />
 *
 * // 要求特定权限
 * <Route
 *   path="/users"
 *   element={
 *     <AuthGuard requiredPermissions={['users:read']}>
 *       <UsersPage />
 *     </AuthGuard>
 *   }
 * />
 * ```
 */
export const AuthGuard: FC<AuthGuardProps> = ({
  children,
  loginPath = '/login',
  fallback = null,
  requiredRoles,
  requiredPermissions,
  forbiddenFallback,
  forbiddenPath = '/403',
}) => {
  const { isAuthenticated, isLoading } = useAuth();
  const { hasRole, hasPermission } = usePermission();
  const location = useLocation();

  // 加载中
  if (isLoading) {
    return <>{fallback}</>;
  }

  // 未登录，重定向到登录页
  if (!isAuthenticated) {
    return <Navigate to={loginPath} state={{ from: location.pathname }} replace />;
  }

  // 检查角色（满足其一即可）
  if (requiredRoles && requiredRoles.length > 0) {
    const hasRequiredRole = hasRole(requiredRoles);

    if (!hasRequiredRole) {
      if (forbiddenFallback) {
        return <>{forbiddenFallback}</>;
      }
      return <Navigate to={forbiddenPath} replace />;
    }
  }

  // 检查权限（满足其一即可）
  if (requiredPermissions && requiredPermissions.length > 0) {
    const hasRequiredPermission = hasPermission(requiredPermissions);

    if (!hasRequiredPermission) {
      if (forbiddenFallback) {
        return <>{forbiddenFallback}</>;
      }
      return <Navigate to={forbiddenPath} replace />;
    }
  }

  return <>{children}</>;
};

export default AuthGuard;
