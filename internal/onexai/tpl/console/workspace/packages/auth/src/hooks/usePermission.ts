/**
 * usePermission Hook - 权限检查
 */

import { useCallback, useMemo } from 'react';
import { useAuthContext } from '../components/AuthContext';

/**
 * usePermission 返回值
 */
export interface UsePermissionReturn {
  /** 当前用户角色列表 */
  roles: string[];
  /** 当前用户权限列表 */
  permissions: string[];
  /** 检查是否拥有指定角色（满足其一即可） */
  hasRole: (role: string | string[]) => boolean;
  /** 检查是否拥有所有指定角色 */
  hasAllRoles: (roles: string[]) => boolean;
  /** 检查是否拥有指定权限（满足其一即可） */
  hasPermission: (permission: string | string[]) => boolean;
  /** 检查是否拥有所有指定权限 */
  hasAllPermissions: (permissions: string[]) => boolean;
  /** 检查是否是管理员 */
  isAdmin: boolean;
}

/**
 * usePermission Hook
 *
 * 提供权限检查功能
 *
 * @example
 * ```tsx
 * function AdminPanel() {
 *   const { hasRole, hasPermission, isAdmin } = usePermission();
 *
 *   if (!isAdmin && !hasRole('moderator')) {
 *     return <div>Access Denied</div>;
 *   }
 *
 *   return (
 *     <div>
 *       <h1>Admin Panel</h1>
 *       {hasPermission('users:write') && <UserEditor />}
 *       {hasPermission('settings:write') && <SettingsEditor />}
 *     </div>
 *   );
 * }
 * ```
 */
export function usePermission(): UsePermissionReturn {
  const { state } = useAuthContext();

  const roles = useMemo(() => state.user?.roles ?? [], [state.user?.roles]);
  const permissions = useMemo(() => state.user?.permissions ?? [], [state.user?.permissions]);

  /**
   * 检查是否拥有指定角色（满足其一即可）
   */
  const hasRole = useCallback(
    (role: string | string[]): boolean => {
      if (!state.user) return false;

      const checkRoles = Array.isArray(role) ? role : [role];
      return checkRoles.some(r => roles.includes(r));
    },
    [state.user, roles]
  );

  /**
   * 检查是否拥有所有指定角色
   */
  const hasAllRoles = useCallback(
    (checkRoles: string[]): boolean => {
      if (!state.user) return false;
      return checkRoles.every(r => roles.includes(r));
    },
    [state.user, roles]
  );

  /**
   * 检查是否拥有指定权限（满足其一即可）
   */
  const hasPermission = useCallback(
    (permission: string | string[]): boolean => {
      if (!state.user) return false;

      const checkPermissions = Array.isArray(permission) ? permission : [permission];
      return checkPermissions.some(p => permissions.includes(p));
    },
    [state.user, permissions]
  );

  /**
   * 检查是否拥有所有指定权限
   */
  const hasAllPermissions = useCallback(
    (checkPermissions: string[]): boolean => {
      if (!state.user) return false;
      return checkPermissions.every(p => permissions.includes(p));
    },
    [state.user, permissions]
  );

  /**
   * 检查是否是管理员
   */
  const isAdmin = useMemo(() => {
    return hasRole(['admin', 'administrator', 'super_admin', 'superadmin']);
  }, [hasRole]);

  return {
    roles,
    permissions,
    hasRole,
    hasAllRoles,
    hasPermission,
    hasAllPermissions,
    isAdmin,
  };
}

export default usePermission;
