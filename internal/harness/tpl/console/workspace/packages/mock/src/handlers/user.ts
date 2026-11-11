import { http, delay as mswDelay } from 'msw';
import { faker } from '@faker-js/faker/locale/zh_CN';
import {
  success,
  error,
  httpError,
  paginated,
  getPaginationParams,
  getPathParams,
  getAuthToken,
  generateId,
  parseSearchParams,
} from '../utils';
import type { UserInfo } from '../types';

/**
 * 用户状态
 */
type UserStatus = 'active' | 'inactive' | 'locked';

/**
 * 用户记录（包含密码等敏感信息）
 */
interface UserRecord extends UserInfo {
  password?: string;
}

/**
 * Mock 用户数据库
 */
const userDatabase: Map<string, UserRecord> = new Map();

// 初始化测试数据
function initMockUsers(): void {
  const statuses: UserStatus[] = ['active', 'inactive', 'locked'];
  const departments = ['技术部', '产品部', '运营部', '市场部', '人事部', '财务部'];
  const roles = [['admin', 'user'], ['user'], ['user', 'editor'], ['user', 'viewer']];

  for (let i = 1; i <= 50; i++) {
    const id = String(i);
    const randomRoles = roles[Math.floor(Math.random() * roles.length)] ?? ['user'];
    const randomStatus = statuses[Math.floor(Math.random() * statuses.length)] ?? 'active';
    const user: UserRecord = {
      id,
      username: i === 1 ? 'admin' : faker.internet.username(),
      nickname: i === 1 ? '超级管理员' : faker.person.fullName(),
      email: i === 1 ? 'admin@nexus.com' : faker.internet.email(),
      phone: faker.phone.number(),
      avatar: `https://api.dicebear.com/7.x/avataaars/svg?seed=${i}`,
      roles: i === 1 ? ['admin', 'user'] : randomRoles,
      permissions: i === 1 ? ['*'] : ['dashboard:view'],
      department: departments[Math.floor(Math.random() * departments.length)],
      status: i <= 3 ? 'active' : randomStatus,
      createdAt: faker.date.past({ years: 2 }).toISOString().replace('T', ' ').substring(0, 19),
      updatedAt: faker.date.recent({ days: 30 }).toISOString().replace('T', ' ').substring(0, 19),
    };
    userDatabase.set(id, user);
  }
}

// 初始化数据
initMockUsers();

/**
 * 用户管理 handlers
 *
 * 提供以下接口的 Mock：
 * - GET /api/users - 获取用户列表（分页）
 * - GET /api/users/:id - 获取用户详情
 * - POST /api/users - 创建用户
 * - PUT /api/users/:id - 更新用户
 * - DELETE /api/users/:id - 删除用户
 * - PUT /api/users/:id/status - 更新用户状态
 * - PUT /api/users/:id/password - 重置密码
 */
export const userHandlers = [
  // 获取用户列表
  http.get('/api/users', async ({ request }) => {
    await mswDelay(200);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const pagination = getPaginationParams(request);
    const params = parseSearchParams(request);

    // 过滤条件
    const keyword = params.get('keyword') || '';
    const status = params.get('status') || '';
    const department = params.get('department') || '';

    let users = Array.from(userDatabase.values());

    // 应用过滤
    if (keyword) {
      const lowerKeyword = keyword.toLowerCase();
      users = users.filter(
        u =>
          u.username.toLowerCase().includes(lowerKeyword) ||
          u.nickname.toLowerCase().includes(lowerKeyword) ||
          u.email.toLowerCase().includes(lowerKeyword)
      );
    }

    if (status) {
      users = users.filter(u => u.status === status);
    }

    if (department) {
      users = users.filter(u => u.department === department);
    }

    // 排序（按创建时间倒序）
    users.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime());

    return paginated(users, pagination, users.length);
  }),

  // 获取用户详情
  http.get('/api/users/:id', async ({ request, params }) => {
    await mswDelay(100);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const { id } = getPathParams<{ id: string }>(params);
    const user = userDatabase.get(id);

    if (!user) {
      return error('用户不存在', 40401);
    }

    // 移除敏感信息
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    const { password, ...safeUser } = user;
    return success(safeUser);
  }),

  // 创建用户
  http.post('/api/users', async ({ request }) => {
    await mswDelay(300);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const body = (await request.json()) as Partial<UserRecord>;

    // 验证必填字段
    if (!body.username || !body.email) {
      return error('用户名和邮箱为必填项', 40001);
    }

    // 检查用户名是否已存在
    const exists = Array.from(userDatabase.values()).some(u => u.username === body.username);
    if (exists) {
      return error('用户名已存在', 40002);
    }

    const now = new Date().toISOString().replace('T', ' ').substring(0, 19);
    const newUser: UserRecord = {
      id: generateId(),
      username: body.username,
      nickname: body.nickname || body.username,
      email: body.email,
      phone: body.phone,
      avatar: body.avatar || `https://api.dicebear.com/7.x/avataaars/svg?seed=${body.username}`,
      roles: body.roles || ['user'],
      permissions: body.permissions || ['dashboard:view'],
      department: body.department,
      status: 'active',
      createdAt: now,
      updatedAt: now,
    };

    userDatabase.set(newUser.id, newUser);

    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    const { password, ...safeUser } = newUser;
    return success(safeUser, '创建成功');
  }),

  // 更新用户
  http.put('/api/users/:id', async ({ request, params }) => {
    await mswDelay(200);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const { id } = getPathParams<{ id: string }>(params);
    const user = userDatabase.get(id);

    if (!user) {
      return error('用户不存在', 40401);
    }

    const body = (await request.json()) as Partial<UserRecord>;
    const updatedUser: UserRecord = {
      ...user,
      ...body,
      id: user.id, // 确保 ID 不被修改
      updatedAt: new Date().toISOString().replace('T', ' ').substring(0, 19),
    };

    userDatabase.set(id, updatedUser);

    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    const { password, ...safeUser } = updatedUser;
    return success(safeUser, '更新成功');
  }),

  // 删除用户
  http.delete('/api/users/:id', async ({ request, params }) => {
    await mswDelay(200);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const { id } = getPathParams<{ id: string }>(params);

    if (!userDatabase.has(id)) {
      return error('用户不存在', 40401);
    }

    // 不允许删除 admin
    const user = userDatabase.get(id);
    if (user?.username === 'admin') {
      return error('不能删除管理员账户', 40003);
    }

    userDatabase.delete(id);
    return success(null, '删除成功');
  }),

  // 更新用户状态
  http.put('/api/users/:id/status', async ({ request, params }) => {
    await mswDelay(150);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const { id } = getPathParams<{ id: string }>(params);
    const user = userDatabase.get(id);

    if (!user) {
      return error('用户不存在', 40401);
    }

    const body = (await request.json()) as { status: UserStatus };
    user.status = body.status;
    user.updatedAt = new Date().toISOString().replace('T', ' ').substring(0, 19);
    userDatabase.set(id, user);

    return success(null, '状态更新成功');
  }),

  // 重置密码
  http.put('/api/users/:id/password', async ({ request, params }) => {
    await mswDelay(200);

    const token = getAuthToken(request);
    if (!token) {
      return httpError(401);
    }

    const { id } = getPathParams<{ id: string }>(params);
    const user = userDatabase.get(id);

    if (!user) {
      return error('用户不存在', 40401);
    }

    // 模拟密码重置
    return success(null, '密码重置成功，新密码已发送至用户邮箱');
  }),
];

/**
 * 获取所有 mock 用户（用于测试）
 */
export function getMockUsers(): UserInfo[] {
  return Array.from(userDatabase.values()).map(({ password: _password, ...user }) => user);
}

/**
 * 重置用户数据
 */
export function resetMockUsers(): void {
  userDatabase.clear();
  initMockUsers();
}
