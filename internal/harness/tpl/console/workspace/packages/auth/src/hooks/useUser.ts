/**
 * useUser Hook - 获取当前用户信息
 */

import { useAuthContext, useAuthContextSafe } from '../components/AuthContext';
import type { AuthUser } from '../types';

/**
 * useUser Hook
 *
 * 获取当前登录用户信息
 *
 * @returns 用户信息，未登录时返回 null
 *
 * @example
 * ```tsx
 * function UserProfile() {
 *   const user = useUser();
 *
 *   if (!user) {
 *     return <div>Please login</div>;
 *   }
 *
 *   return (
 *     <div>
 *       <img src={user.avatar} alt={user.name} />
 *       <h1>{user.name}</h1>
 *       <p>{user.email}</p>
 *     </div>
 *   );
 * }
 * ```
 */
export function useUser(): AuthUser | null {
  const { state } = useAuthContext();
  return state.user;
}

/**
 * useUserSafe Hook
 *
 * 安全地获取当前登录用户信息（不要求在 AuthProvider 内）
 *
 * @returns 用户信息，未登录或不在 AuthProvider 内时返回 null
 */
export function useUserSafe(): AuthUser | null {
  const context = useAuthContextSafe();
  return context?.state.user ?? null;
}

/**
 * useRequiredUser Hook
 *
 * 获取当前登录用户信息，如果未登录则抛出错误
 *
 * @returns 用户信息
 * @throws 如果用户未登录
 *
 * @example
 * ```tsx
 * // 在 AuthGuard 保护的路由中使用
 * function Dashboard() {
 *   const user = useRequiredUser();
 *   // user 保证不为 null
 *   return <h1>Welcome, {user.name}</h1>;
 * }
 * ```
 */
export function useRequiredUser(): AuthUser {
  const { state } = useAuthContext();

  if (!state.user) {
    throw new Error('[Auth] useRequiredUser: User is not authenticated');
  }

  return state.user;
}

export default useUser;
