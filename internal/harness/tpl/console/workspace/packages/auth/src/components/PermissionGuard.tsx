/**
 * PermissionGuard - 权限守卫组件
 */

import { type FC, type ReactNode } from 'react';
import { usePermission } from '../hooks/usePermission';

/**
 * PermissionGuard Props
 */
export interface PermissionGuardProps {
  /** 子元素 */
  children: ReactNode;
  /** 需要的角色（满足其一即可） */
  roles?: string | string[];
  /** 需要所有指定角色 */
  allRoles?: string[];
  /** 需要的权限（满足其一即可） */
  permissions?: string | string[];
  /** 需要所有指定权限 */
  allPermissions?: string[];
  /** 权限不足时显示的内容 */
  fallback?: ReactNode;
  /** 是否反转逻辑（没有权限时才显示） */
  reverse?: boolean;
}

/**
 * PermissionGuard 组件
 *
 * 根据用户权限控制内容显示
 *
 * @example
 * ```tsx
 * // 需要 admin 角色
 * <PermissionGuard roles="admin">
 *   <AdminPanel />
 * </PermissionGuard>
 *
 * // 需要任意一个角色
 * <PermissionGuard roles={['admin', 'moderator']}>
 *   <ModeratorPanel />
 * </PermissionGuard>
 *
 * // 需要特定权限
 * <PermissionGuard permissions="users:write">
 *   <button>Edit User</button>
 * </PermissionGuard>
 *
 * // 需要所有权限
 * <PermissionGuard allPermissions={['users:read', 'users:write']}>
 *   <UserEditor />
 * </PermissionGuard>
 *
 * // 显示降级内容
 * <PermissionGuard
 *   roles="admin"
 *   fallback={<span>You don't have permission</span>}
 * >
 *   <AdminButton />
 * </PermissionGuard>
 *
 * // 反转逻辑 - 非管理员才显示
 * <PermissionGuard roles="admin" reverse>
 *   <span>Please contact admin for more features</span>
 * </PermissionGuard>
 * ```
 */
export const PermissionGuard: FC<PermissionGuardProps> = ({
  children,
  roles,
  allRoles,
  permissions,
  allPermissions,
  fallback = null,
  reverse = false,
}) => {
  const { hasRole, hasAllRoles, hasPermission, hasAllPermissions } = usePermission();

  // 检查权限
  let hasAccess = true;

  // 检查角色（满足其一）
  if (roles) {
    const roleArray = Array.isArray(roles) ? roles : [roles];
    hasAccess = hasAccess && hasRole(roleArray);
  }

  // 检查所有角色
  if (allRoles && allRoles.length > 0) {
    hasAccess = hasAccess && hasAllRoles(allRoles);
  }

  // 检查权限（满足其一）
  if (permissions) {
    const permArray = Array.isArray(permissions) ? permissions : [permissions];
    hasAccess = hasAccess && hasPermission(permArray);
  }

  // 检查所有权限
  if (allPermissions && allPermissions.length > 0) {
    hasAccess = hasAccess && hasAllPermissions(allPermissions);
  }

  // 反转逻辑
  if (reverse) {
    hasAccess = !hasAccess;
  }

  if (!hasAccess) {
    return <>{fallback}</>;
  }

  return <>{children}</>;
};

export default PermissionGuard;
