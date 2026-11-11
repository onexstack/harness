/**
 * @nexus/mock handlers
 *
 * 预置的 API Mock handlers 集合
 */

import { authHandlers } from './auth';
import { userHandlers } from './user';
import { commonHandlers } from './common';

/**
 * 所有预置 handlers
 */
export const handlers = [...authHandlers, ...userHandlers, ...commonHandlers];

// 分模块导出
export { authHandlers } from './auth';
export { userHandlers } from './user';
export { commonHandlers } from './common';

// 导出辅助函数
export { createMockUser, addMockUser } from './auth';
export { getMockUsers, resetMockUsers } from './user';
export { addEnumConfig, getEnumConfig } from './common';
