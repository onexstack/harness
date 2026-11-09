/**
 * useToken Hook - Token 相关功能
 */

import { useCallback, useMemo } from 'react';
import { useAuthContext } from '../components/AuthContext';
import { parseJwtPayload, isTokenExpired, getTokenRemainingTime } from '../core/token';
import type { JwtPayload } from '../types';

/**
 * useToken 返回值
 */
export interface UseTokenReturn {
  /** 当前 Access Token */
  token: string | null;
  /** 当前 Refresh Token */
  refreshToken: string | null;
  /** Token 是否有效 */
  isValid: boolean;
  /** Token 是否已过期 */
  isExpired: boolean;
  /** Token 剩余有效时间（秒） */
  remainingTime: number;
  /** Token 的 JWT Payload */
  payload: JwtPayload | null;
  /** 刷新 Token */
  refresh: () => Promise<void>;
  /** 获取 Authorization Header */
  getAuthHeader: () => string | null;
}

/**
 * useToken Hook
 *
 * 提供 Token 相关功能
 *
 * @example
 * ```tsx
 * function ApiClient() {
 *   const { token, isValid, getAuthHeader, refresh } = useToken();
 *
 *   const fetchData = async () => {
 *     if (!isValid) {
 *       await refresh();
 *     }
 *
 *     const response = await fetch('/api/data', {
 *       headers: {
 *         Authorization: getAuthHeader() || '',
 *       },
 *     });
 *
 *     return response.json();
 *   };
 *
 *   // ...
 * }
 * ```
 */
export function useToken(): UseTokenReturn {
  const { state, refreshToken: doRefresh } = useAuthContext();

  const token = state.token;
  const refreshToken = state.refreshToken;

  /**
   * Token 的 JWT Payload
   */
  const payload = useMemo(() => {
    if (!token) return null;
    return parseJwtPayload(token);
  }, [token]);

  /**
   * Token 是否已过期
   */
  const isExpired = useMemo(() => {
    if (!token) return true;
    return isTokenExpired(token);
  }, [token]);

  /**
   * Token 是否有效
   */
  const isValid = useMemo(() => {
    return !!token && !isExpired;
  }, [token, isExpired]);

  /**
   * Token 剩余有效时间（秒）
   */
  const remainingTime = useMemo(() => {
    if (!token) return 0;
    return getTokenRemainingTime(token);
  }, [token]);

  /**
   * 刷新 Token
   */
  const refresh = useCallback(async () => {
    await doRefresh();
  }, [doRefresh]);

  /**
   * 获取 Authorization Header
   */
  const getAuthHeader = useCallback(() => {
    if (!token) return null;
    return `Bearer ${token}`;
  }, [token]);

  return {
    token,
    refreshToken,
    isValid,
    isExpired,
    remainingTime,
    payload,
    refresh,
    getAuthHeader,
  };
}

export default useToken;
