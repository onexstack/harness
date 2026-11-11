/**
 * Token Utilities - JWT 令牌工具函数
 */

import type { JwtPayload } from '../types';

/**
 * Base64 URL 解码
 */
function base64UrlDecode(str: string): string {
  // 替换 URL 安全字符
  let base64 = str.replace(/-/g, '+').replace(/_/g, '/');

  // 补齐 padding
  const padding = base64.length % 4;
  if (padding) {
    base64 += '='.repeat(4 - padding);
  }

  try {
    return decodeURIComponent(
      atob(base64)
        .split('')
        .map(c => '%' + ('00' + c.charCodeAt(0).toString(16)).slice(-2))
        .join('')
    );
  } catch {
    return atob(base64);
  }
}

/**
 * 解析 JWT Token 的 payload
 * 注意：这只是解码，不验证签名
 */
export function parseJwtPayload(token: string): JwtPayload | null {
  if (!token) return null;

  try {
    const parts = token.split('.');
    if (parts.length !== 3 || !parts[1]) {
      console.warn('[Auth] Invalid JWT format');
      return null;
    }

    const payload = base64UrlDecode(parts[1]);
    return JSON.parse(payload) as JwtPayload;
  } catch (error) {
    console.warn('[Auth] Failed to parse JWT:', error);
    return null;
  }
}

/**
 * 检查 Token 是否已过期
 */
export function isTokenExpired(token: string, offsetSeconds: number = 0): boolean {
  const payload = parseJwtPayload(token);
  if (!payload || !payload.exp) {
    return true;
  }

  const now = Math.floor(Date.now() / 1000);
  return payload.exp - offsetSeconds < now;
}

/**
 * 获取 Token 的过期时间（Unix timestamp）
 */
export function getTokenExpiration(token: string): number | null {
  const payload = parseJwtPayload(token);
  return payload?.exp ?? null;
}

/**
 * 获取 Token 剩余有效时间（秒）
 */
export function getTokenRemainingTime(token: string): number {
  const exp = getTokenExpiration(token);
  if (!exp) return 0;

  const now = Math.floor(Date.now() / 1000);
  const remaining = exp - now;
  return remaining > 0 ? remaining : 0;
}

/**
 * 从 Token 中提取用户信息
 */
export function extractUserFromToken(token: string): {
  id: string;
  username?: string;
  email?: string;
  roles?: string[];
  permissions?: string[];
} | null {
  const payload = parseJwtPayload(token);
  if (!payload) return null;

  return {
    id: payload.sub,
    username: payload.username,
    email: payload.email,
    roles: payload.roles,
    permissions: payload.permissions,
  };
}

/**
 * 格式化 Authorization Header
 */
export function formatAuthHeader(token: string, type: 'Bearer' | 'Basic' = 'Bearer'): string {
  return `${type} ${token}`;
}

/**
 * 从 Authorization Header 中提取 Token
 */
export function extractTokenFromHeader(header: string): string | null {
  if (!header) return null;

  const parts = header.split(' ');
  if (parts.length !== 2) return null;

  const scheme = parts[0];
  const token = parts[1];
  if (!scheme || scheme.toLowerCase() !== 'bearer') return null;

  return token ?? null;
}
