/**
 * Mock 模块入口
 *
 * 导出 mock 启动函数和 handlers
 */

import { createMockStarter } from '@nexus/mock/browser';
import { handlers } from './handlers';

/**
 * Mock 启动函数
 *
 * 在开发环境自动启用，可通过以下方式控制：
 * - 环境变量 VITE_MOCK_ENABLED=true/false
 * - localStorage.setItem('mock-enabled', 'true/false')
 */
export const startMock = createMockStarter({
  handlers,
  // quiet: true, // 取消注释可关闭 MSW 日志
  onUnhandledRequest: 'bypass', // 未匹配的请求放行到真实 API
});

export { handlers };
