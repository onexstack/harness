/**
 * @nexus/mock - API Mock 工具包
 *
 * 基于 MSW (Mock Service Worker) 的 API Mock 解决方案
 *
 * @example
 * ```ts
 * // 在应用入口使用
 * import { setupMock } from '@nexus/mock/browser';
 * import { handlers } from '@nexus/mock/handlers';
 *
 * // 启动 mock
 * await setupMock({ handlers });
 *
 * // 然后渲染应用
 * createRoot(document.getElementById('root')!).render(<App />);
 * ```
 *
 * @example
 * ```ts
 * // 自定义 handlers
 * import { http } from 'msw';
 * import { success, paginated } from '@nexus/mock';
 *
 * const customHandlers = [
 *   http.get('/api/my-resource', () => {
 *     return success({ message: 'Hello!' });
 *   }),
 * ];
 * ```
 */

// 类型定义
export type {
  MockConfig,
  ApiResponse,
  PaginationParams,
  PaginatedData,
  UserInfo,
  LoginCredentials,
  TokenInfo,
  LoginResponse,
} from './types';

// 工具函数
export {
  success,
  error,
  httpError,
  paginated,
  delay,
  randomDelay,
  parseSearchParams,
  getPaginationParams,
  getPathParams,
  generateId,
  generateToken,
  getAuthToken,
  isAuthenticated,
} from './utils';

// 重新导出 MSW 核心模块
export { http, HttpResponse, delay as mswDelay } from 'msw';
export type { HttpHandler, HttpResponseResolver } from 'msw';
