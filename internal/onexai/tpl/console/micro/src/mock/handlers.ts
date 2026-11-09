/**
 * __PASCAL_NAME__ Mock Handlers
 *
 * 本文件定义应用的 API Mock handlers
 * 可以导入 @nexus/mock 提供的预置 handlers，也可以自定义
 */

import { http } from 'msw';
import { handlers as baseHandlers } from '@nexus/mock/handlers';
import { success } from '@nexus/mock';
// 如需分页功能，可使用: import { paginated, getPaginationParams } from '@nexus/mock';

/**
 * 应用特定的 Mock 数据
 */
const dashboardStats = {
  totalUsers: 1234,
  activeUsers: 856,
  todayLogins: 128,
  newUsers: 45,
};

/**
 * 应用特定的 handlers
 */
const appHandlers = [
  // Dashboard 统计数据
  http.get('/api/dashboard/stats', async () => {
    return success(dashboardStats);
  }),

  // 在这里添加更多应用特定的 mock handlers
  // http.get('/api/your-endpoint', async () => {
  //   return success({ message: 'Hello!' });
  // }),
];

/**
 * 导出所有 handlers
 * 包含基础 handlers（认证、用户等）和应用特定 handlers
 */
export const handlers = [...baseHandlers, ...appHandlers];

/**
 * 只导出应用特定的 handlers（用于部分覆盖场景）
 */
export { appHandlers };
