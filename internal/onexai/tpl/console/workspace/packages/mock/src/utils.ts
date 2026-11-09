import { HttpResponse } from 'msw';
import type { ApiResponse, PaginatedData, PaginationParams } from './types';

/**
 * 创建成功响应
 */
export function success<T>(data: T, message = 'success') {
  const response: ApiResponse<T> = {
    code: 0,
    message,
    data,
    timestamp: Date.now(),
  };
  return HttpResponse.json(response);
}

/**
 * 创建错误响应
 */
export function error(message: string, code = 500, statusCode = 200) {
  const response: ApiResponse<null> = {
    code,
    message,
    data: null,
    timestamp: Date.now(),
  };
  return HttpResponse.json(response, { status: statusCode });
}

/**
 * 创建 HTTP 错误响应
 */
export function httpError(statusCode: number, message?: string) {
  const defaultMessages: Record<number, string> = {
    400: 'Bad Request',
    401: 'Unauthorized',
    403: 'Forbidden',
    404: 'Not Found',
    500: 'Internal Server Error',
  };
  return HttpResponse.json(
    {
      code: statusCode,
      message: message || defaultMessages[statusCode] || 'Error',
      data: null,
      timestamp: Date.now(),
    },
    { status: statusCode }
  );
}

/**
 * 创建分页响应
 */
export function paginated<T>(list: T[], params: PaginationParams, total?: number) {
  const page = params.page || params.current || 1;
  const pageSize = params.pageSize || params.size || 10;
  const totalCount = total ?? list.length;
  const totalPages = Math.ceil(totalCount / pageSize);

  // 分页切片
  const start = (page - 1) * pageSize;
  const end = start + pageSize;
  const pagedList = total !== undefined ? list : list.slice(start, end);

  const paginatedData: PaginatedData<T> = {
    list: pagedList,
    total: totalCount,
    page,
    pageSize,
    totalPages,
  };

  return success(paginatedData);
}

/**
 * 延迟响应（模拟网络延迟）
 */
export function delay(ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms));
}

/**
 * 随机延迟响应
 */
export function randomDelay(min = 100, max = 500): Promise<void> {
  const ms = Math.floor(Math.random() * (max - min + 1)) + min;
  return delay(ms);
}

/**
 * 解析查询参数
 */
export function parseSearchParams(request: Request): URLSearchParams {
  const url = new URL(request.url);
  return url.searchParams;
}

/**
 * 获取分页参数
 */
export function getPaginationParams(request: Request): PaginationParams {
  const params = parseSearchParams(request);
  return {
    page: parseInt(params.get('page') || params.get('current') || '1', 10),
    pageSize: parseInt(params.get('pageSize') || params.get('size') || '10', 10),
  };
}

/**
 * 解析路径参数
 * @example
 * // URL: /api/users/123
 * // Pattern: /api/users/:id
 * // Returns: { id: '123' }
 */
export function getPathParams<T extends Record<string, string>>(
  params: Record<string, string | readonly string[] | undefined>
): T {
  const result: Record<string, string> = {};
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined) {
      result[key] = Array.isArray(value) ? (value[0] ?? '') : value;
    }
  }
  return result as T;
}

/**
 * 生成随机 ID
 */
export function generateId(): string {
  return Math.random().toString(36).substring(2, 15) + Date.now().toString(36);
}

/**
 * Base64 URL 编码
 */
function base64UrlEncode(str: string): string {
  return btoa(str).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

/**
 * Base64 URL 解码
 */
function base64UrlDecode(str: string): string {
  // 补齐 padding
  let base64 = str.replace(/-/g, '+').replace(/_/g, '/');
  while (base64.length % 4) {
    base64 += '=';
  }
  return atob(base64);
}

/**
 * 解析 JWT Token 的 payload
 */
export function parseJwtPayload(token: string): Record<string, any> | null {
  try {
    const parts = token.split('.');
    if (parts.length !== 3) {
      return null;
    }
    const payloadPart = parts[1];
    if (!payloadPart) {
      return null;
    }
    const payload = base64UrlDecode(payloadPart);
    return JSON.parse(payload);
  } catch {
    return null;
  }
}

/**
 * 生成 Mock JWT Token
 * 生成符合 JWT 格式的 token，包含有效的 header、payload 和 signature
 * @param expiresInSeconds token 过期时间（秒）
 * @param username 用户名，用于在 token 中编码用户信息（可选）
 */
export function generateToken(expiresInSeconds = 7200, username?: string): string {
  const header = {
    alg: 'HS256',
    typ: 'JWT',
  };

  const now = Math.floor(Date.now() / 1000);
  const payload: Record<string, any> = {
    sub: generateId(),
    iat: now,
    exp: now + expiresInSeconds,
    jti: generateId(),
  };

  // 如果提供了用户名，将其编码到 token 中，以便刷新页面后能够恢复用户信息
  if (username) {
    payload.username = username;
  }

  const headerEncoded = base64UrlEncode(JSON.stringify(header));
  const payloadEncoded = base64UrlEncode(JSON.stringify(payload));
  // Mock signature（实际环境中应该使用真正的签名）
  const signature = base64UrlEncode('mock-signature-' + generateId());

  return `${headerEncoded}.${payloadEncoded}.${signature}`;
}

/**
 * 从 Authorization header 获取 token
 */
export function getAuthToken(request: Request): string | null {
  const auth = request.headers.get('Authorization');
  if (!auth) return null;

  // 处理多种可能的格式：Bearer <token> 或 bearer <token>
  const parts = auth.trim().split(/\s+/);
  if (parts.length < 2) return null;

  const type = parts[0];
  if (!type) return null;

  const token = parts.slice(1).join(' '); // 处理 token 中包含空格的情况（虽然不应该）

  if (type.toLowerCase() !== 'bearer') return null;
  return token.trim() || null;
}

/**
 * 检查是否有有效的认证 token
 */
export function isAuthenticated(request: Request): boolean {
  return getAuthToken(request) !== null;
}
