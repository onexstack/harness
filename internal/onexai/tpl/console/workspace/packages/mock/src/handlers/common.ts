import { http, delay as mswDelay } from 'msw';
import { success, httpError, getAuthToken } from '../utils';

/**
 * 通用 Mock handlers
 *
 * 提供以下接口的 Mock：
 * - GET /api/health - 健康检查
 * - GET /api/config - 获取系统配置
 * - GET /api/enums/:type - 获取枚举值
 */

/**
 * 系统配置
 */
const systemConfig = {
  siteName: 'Nexus Platform',
  logo: '/logo.svg',
  copyright: '© 2024 Nexus. All rights reserved.',
  version: '1.0.0',
  features: {
    darkMode: true,
    i18n: true,
    notification: true,
  },
  upload: {
    maxSize: 10 * 1024 * 1024, // 10MB
    allowedTypes: ['image/jpeg', 'image/png', 'image/gif', 'application/pdf'],
  },
};

/**
 * 枚举配置
 */
const enumConfigs: Record<string, { label: string; value: string; color?: string }[]> = {
  userStatus: [
    { label: '正常', value: 'active', color: 'success' },
    { label: '禁用', value: 'inactive', color: 'default' },
    { label: '锁定', value: 'locked', color: 'error' },
  ],
  roleType: [
    { label: '管理员', value: 'admin', color: 'purple' },
    { label: '普通用户', value: 'user', color: 'blue' },
    { label: '访客', value: 'guest', color: 'default' },
  ],
  environment: [
    { label: '开发环境', value: 'dev', color: 'blue' },
    { label: '测试环境', value: 'test', color: 'orange' },
    { label: '预发布环境', value: 'staging', color: 'purple' },
    { label: '生产环境', value: 'prod', color: 'green' },
  ],
  appStatus: [
    { label: '在线', value: 'online', color: 'success' },
    { label: '离线', value: 'offline', color: 'default' },
    { label: '异常', value: 'error', color: 'error' },
    { label: '部署中', value: 'deploying', color: 'processing' },
  ],
};

export const commonHandlers = [
  // 健康检查
  http.get('/api/health', async () => {
    return success({
      status: 'ok',
      timestamp: Date.now(),
      uptime: Math.floor(process.uptime?.() || 0),
    });
  }),

  // 获取系统配置
  http.get('/api/config', async ({ request }) => {
    await mswDelay(100);

    const token = getAuthToken(request);
    if (!token) {
      // 公开配置（未登录也可访问）
      return success({
        siteName: systemConfig.siteName,
        logo: systemConfig.logo,
        version: systemConfig.version,
      });
    }

    // 完整配置
    return success(systemConfig);
  }),

  // 获取枚举值
  http.get('/api/enums/:type', async ({ params }) => {
    await mswDelay(50);

    const type = Array.isArray(params.type) ? params.type[0] : params.type;
    const enumConfig = enumConfigs[type];

    if (!enumConfig) {
      return httpError(404, `枚举类型 ${type} 不存在`);
    }

    return success(enumConfig);
  }),

  // 批量获取枚举
  http.get('/api/enums', async () => {
    await mswDelay(100);
    return success(enumConfigs);
  }),
];

/**
 * 添加自定义枚举
 */
export function addEnumConfig(
  type: string,
  options: { label: string; value: string; color?: string }[]
): void {
  enumConfigs[type] = options;
}

/**
 * 获取枚举配置
 */
export function getEnumConfig(type: string) {
  return enumConfigs[type];
}
