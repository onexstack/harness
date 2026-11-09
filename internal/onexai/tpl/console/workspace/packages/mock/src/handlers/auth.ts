import { http, delay as mswDelay, HttpResponse } from 'msw';
import { faker } from '@faker-js/faker/locale/zh_CN';
import { httpError, generateToken, getAuthToken, randomDelay, parseJwtPayload } from '../utils';
import type { UserInfo, LoginCredentials } from '../types';

/**
 * Mock 用户数据存储
 */
const mockUsers: Map<string, { user: UserInfo; password: string }> = new Map();

// 预置测试用户
mockUsers.set('admin', {
  user: {
    id: '1',
    username: 'admin',
    nickname: '超级管理员',
    email: 'admin@nexus.com',
    phone: '13800138000',
    avatar: 'https://api.dicebear.com/7.x/avataaars/svg?seed=admin',
    roles: ['admin', 'user'],
    permissions: ['*'],
    department: '技术部',
    status: 'active',
    createdAt: '2024-01-01 00:00:00',
    updatedAt: new Date().toISOString(),
  },
  password: 'admin123',
});

mockUsers.set('user', {
  user: {
    id: '2',
    username: 'user',
    nickname: '普通用户',
    email: 'user@nexus.com',
    phone: '13800138001',
    avatar: 'https://api.dicebear.com/7.x/avataaars/svg?seed=user',
    roles: ['user'],
    permissions: ['dashboard:view', 'profile:view', 'profile:edit'],
    department: '产品部',
    status: 'active',
    createdAt: '2024-03-15 10:00:00',
    updatedAt: new Date().toISOString(),
  },
  password: 'user123',
});

/**
 * Token 存储（模拟服务端 session）
 */
const tokenStore: Map<string, { user: UserInfo; expiresAt: number }> = new Map();

/**
 * RefreshToken 存储
 */
const refreshTokenStore: Map<string, { user: UserInfo; expiresAt: number }> = new Map();

/**
 * LDAP 登录响应格式（与 @nexus/auth LDAP provider 匹配）
 */
interface LdapLoginResponse {
  token: string;
  refreshToken?: string;
  expiresIn?: number;
  user?: {
    id: string;
    username: string;
    email: string;
    name: string;
    avatar?: string;
    roles: string[];
    permissions?: string[];
  };
}

/**
 * 创建并存储 token
 */
function createSession(user: UserInfo): LdapLoginResponse {
  const expiresIn = 7200; // 2 小时
  const refreshExpiresIn = 7 * 24 * 3600; // 7 天
  // 将用户名编码到 token 中，以便刷新页面后能够恢复用户信息
  const token = generateToken(expiresIn, user.username);
  const refreshToken = generateToken(refreshExpiresIn, user.username);

  // 存储 access token（确保 token 不为空且已 trim）
  // 注意：即使页面刷新后 tokenStore 会清空，我们仍然可以通过解析 token 来恢复用户信息
  const trimmedToken = token.trim();
  if (!trimmedToken) {
    throw new Error('Generated token is empty');
  }
  tokenStore.set(trimmedToken, {
    user,
    expiresAt: Date.now() + expiresIn * 1000,
  });

  // 存储 refresh token
  refreshTokenStore.set(refreshToken.trim(), {
    user,
    expiresAt: Date.now() + refreshExpiresIn * 1000,
  });

  return {
    token: trimmedToken, // 返回 trim 后的 token
    refreshToken: refreshToken.trim(),
    expiresIn,
    user: {
      id: user.id,
      username: user.username,
      email: user.email,
      name: user.nickname, // nickname -> name
      avatar: user.avatar,
      roles: user.roles,
      permissions: user.permissions,
    },
  };
}

/**
 * 验证 refresh token 并获取用户
 * 支持两种方式：
 * 1. 从 refreshTokenStore 中查找（如果存在，说明是当前会话）
 * 2. 从 token 的 payload 中解析用户名，然后从 mockUsers 中恢复用户信息（用于页面刷新后）
 */
function validateRefreshToken(refreshToken: string): UserInfo | null {
  const trimmedToken = refreshToken.trim();

  // 首先尝试从 refreshTokenStore 中查找（当前会话）
  const session = refreshTokenStore.get(trimmedToken);
  if (session) {
    if (session.expiresAt < Date.now()) {
      refreshTokenStore.delete(trimmedToken);
      return null;
    }
    return session.user;
  }

  // 如果 refreshTokenStore 中没有（可能是页面刷新后），尝试从 token 中解析用户信息
  const payload = parseJwtPayload(trimmedToken);
  if (!payload) {
    return null;
  }

  // 检查 token 是否过期
  const now = Math.floor(Date.now() / 1000);
  if (payload.exp && payload.exp < now) {
    return null;
  }

  // 从 token 中提取用户名
  const username = payload.username;
  if (!username) {
    return null;
  }

  // 从 mockUsers 中恢复用户信息
  const userData = mockUsers.get(username);
  if (!userData) {
    return null;
  }

  // 将恢复的 session 重新存储到 refreshTokenStore（可选，用于后续快速查找）
  const expiresAt = payload.exp ? payload.exp * 1000 : Date.now() + 7 * 24 * 3600 * 1000;
  refreshTokenStore.set(trimmedToken, {
    user: userData.user,
    expiresAt,
  });

  return userData.user;
}

/**
 * 验证 token 并获取用户
 * 支持两种方式：
 * 1. 从 tokenStore 中查找（如果存在，说明是当前会话）
 * 2. 从 token 的 payload 中解析用户名，然后从 mockUsers 中恢复用户信息（用于页面刷新后）
 */
function validateToken(token: string): UserInfo | null {
  if (!token || token.trim() === '') {
    console.warn('[Mock Auth] Empty token provided');
    return null;
  }

  // 确保 token 已 trim，与存储时保持一致
  const trimmedToken = token.trim();

  // 首先尝试从 tokenStore 中查找（当前会话）
  const session = tokenStore.get(trimmedToken);
  if (session) {
    const now = Date.now();
    if (session.expiresAt < now) {
      tokenStore.delete(trimmedToken);
      console.warn('[Mock Auth] Token expired:', {
        token: token.substring(0, 20) + '...',
        expiresAt: new Date(session.expiresAt).toISOString(),
        now: new Date(now).toISOString(),
        expiredBy: now - session.expiresAt,
      });
      return null;
    }
    return session.user;
  }

  // 如果 tokenStore 中没有（可能是页面刷新后），尝试从 token 中解析用户信息
  const payload = parseJwtPayload(trimmedToken);
  if (!payload) {
    console.warn('[Mock Auth] Invalid token format');
    return null;
  }

  // 检查 token 是否过期
  const now = Math.floor(Date.now() / 1000);
  if (payload.exp && payload.exp < now) {
    console.warn('[Mock Auth] Token expired:', {
      token: token.substring(0, 20) + '...',
      exp: payload.exp,
      now,
      expiredBy: now - payload.exp,
    });
    return null;
  }

  // 从 token 中提取用户名
  const username = payload.username;
  if (!username) {
    console.warn('[Mock Auth] No username in token payload');
    return null;
  }

  // 从 mockUsers 中恢复用户信息
  const userData = mockUsers.get(username);
  if (!userData) {
    console.warn('[Mock Auth] User not found:', username);
    return null;
  }

  // 将恢复的 session 重新存储到 tokenStore（可选，用于后续快速查找）
  const expiresAt = payload.exp ? payload.exp * 1000 : Date.now() + 7200 * 1000;
  tokenStore.set(trimmedToken, {
    user: userData.user,
    expiresAt,
  });

  return userData.user;
}

/**
 * Auth handlers
 *
 * 提供以下接口的 Mock：
 * - POST /api/auth/login - 登录
 * - POST /api/auth/logout - 登出
 * - GET /api/auth/userinfo - 获取用户信息
 * - POST /api/auth/refresh - 刷新 token
 */
export const authHandlers = [
  // 登录
  http.post('/api/auth/login', async ({ request }: { request: Request }) => {
    await randomDelay(200, 500);

    const body = (await request.json()) as LoginCredentials;
    const { username, password } = body;

    // 验证用户
    const userData = mockUsers.get(username);
    if (!userData) {
      return HttpResponse.json({ code: 'USER_NOT_FOUND', message: '用户不存在' }, { status: 401 });
    }

    if (userData.password !== password) {
      return HttpResponse.json(
        { code: 'INVALID_CREDENTIALS', message: '用户名或密码错误' },
        { status: 401 }
      );
    }

    if (userData.user.status !== 'active') {
      return HttpResponse.json(
        { code: 'ACCOUNT_DISABLED', message: '账户已被禁用' },
        { status: 403 }
      );
    }

    // 创建 session，返回 LDAP provider 期望的格式
    const response = createSession(userData.user);
    console.warn('[Mock Auth] Session created:', {
      token: response.token.substring(0, 20) + '...',
      username: userData.user.username,
      storeSize: tokenStore.size,
    });
    return HttpResponse.json(response);
  }),

  // 登出
  http.post('/api/auth/logout', async ({ request }: { request: Request }) => {
    await mswDelay(100);

    const token = getAuthToken(request);
    if (token) {
      tokenStore.delete(token);
    }

    return HttpResponse.json({ success: true });
  }),

  // 获取用户信息（返回 LDAP provider 期望的格式）
  http.get('/api/auth/userinfo', async ({ request }: { request: Request }) => {
    await randomDelay(100, 300);

    const authHeader = request.headers.get('Authorization');
    const token = getAuthToken(request);

    if (!token) {
      console.warn('[Mock Auth] No token in request:', {
        hasAuthHeader: !!authHeader,
        authHeader: authHeader ? authHeader.substring(0, 30) + '...' : null,
        allHeaders: Object.fromEntries(request.headers.entries()),
      });
      return httpError(401, '未登录');
    }

    console.warn('[Mock Auth] Validating token:', {
      token: token.substring(0, 30) + '...',
      tokenLength: token.length,
      storeSize: tokenStore.size,
    });

    const user = validateToken(token);
    if (!user) {
      // validateToken 内部已经记录了详细的错误信息
      return httpError(401, 'Token 无效或已过期');
    }

    // 返回 LdapUserInfoResponse 格式
    return HttpResponse.json({
      id: user.id,
      username: user.username,
      email: user.email,
      name: user.nickname,
      avatar: user.avatar,
      roles: user.roles,
      permissions: user.permissions,
      department: user.department,
    });
  }),

  // 刷新 token（从 body 读取 refreshToken）
  http.post('/api/auth/refresh', async ({ request }: { request: Request }) => {
    await mswDelay(100);

    // LDAP provider 通过 body 传递 refreshToken
    const body = (await request.json()) as { refreshToken?: string };
    const { refreshToken } = body;

    if (!refreshToken) {
      return httpError(401, '未提供 refreshToken');
    }

    const user = validateRefreshToken(refreshToken);
    if (!user) {
      return httpError(401, 'RefreshToken 无效或已过期');
    }

    // 删除旧 refresh token
    refreshTokenStore.delete(refreshToken);

    // 创建新 session（包含新的 token 和 refreshToken）
    const response = createSession(user);

    // 返回与登录相同的格式
    return HttpResponse.json(response);
  }),
];

/**
 * 创建随机用户（用于测试）
 */
export function createMockUser(): UserInfo {
  return {
    id: faker.string.uuid(),
    username: faker.internet.username(),
    nickname: faker.person.fullName(),
    email: faker.internet.email(),
    phone: faker.phone.number(),
    avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=${faker.string.alphanumeric(8)}`,
    roles: ['user'],
    permissions: ['dashboard:view'],
    department: faker.company.name(),
    status: 'active',
    createdAt: faker.date.past().toISOString(),
    updatedAt: faker.date.recent().toISOString(),
  };
}

/**
 * 添加测试用户
 */
export function addMockUser(username: string, password: string, user?: Partial<UserInfo>): void {
  const fullUser: UserInfo = {
    ...createMockUser(),
    username,
    ...user,
  };
  mockUsers.set(username, { user: fullUser, password });
}
