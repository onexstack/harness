import { setupWorker, type SetupWorker } from 'msw/browser';
import type { HttpHandler } from 'msw';
import type { MockConfig } from './types';

let worker: SetupWorker | null = null;

/**
 * 默认配置
 */
const defaultConfig: Required<MockConfig> = {
  enabled: true,
  handlers: [],
  serviceWorkerUrl: '/mockServiceWorker.js',
  quiet: false,
  onUnhandledRequest: 'bypass',
};

/**
 * 获取环境变量
 * 仅使用 process.env（Rsbuild 构建时注入）
 */
function getEnvVar(key: string): string | undefined {
  try {
    if (typeof process !== 'undefined' && process.env?.[key]) {
      return process.env[key];
    }
  } catch {
    // 忽略错误
  }

  return undefined;
}

/**
 * 判断是否为生产环境
 * 仅使用 process.env.NODE_ENV（Rsbuild 构建时注入）
 */
function isProduction(): boolean {
  try {
    if (typeof process !== 'undefined') {
      const nodeEnv = process.env?.NODE_ENV;
      if (nodeEnv === 'production') {
        return true;
      }
      // 如果明确是 development，则不是生产环境
      if (nodeEnv === 'development') {
        return false;
      }
    }
  } catch {
    // 忽略错误
  }

  // 默认情况下，如果无法判断，假设是开发环境（更安全）
  // 这样可以确保开发环境默认启用 Mock
  return false;
}

/**
 * 判断是否应该启用 Mock
 *
 * 优先级（从高到低）：
 * 1. localStorage 的 mock-enabled（运行时控制，最高优先级）
 * 2. PUBLIC_MOCK_ENABLED 环境变量（构建时控制）
 * 3. 生产环境默认禁用
 * 4. 开发环境默认启用
 */
export function shouldEnableMock(): boolean {
  // 1. 优先检查 localStorage（运行时控制，最灵活）
  if (typeof localStorage !== 'undefined') {
    const localEnabled = localStorage.getItem('mock-enabled');
    if (localEnabled === 'false') {
      return false;
    }
    if (localEnabled === 'true') {
      return true;
    }
  }

  // 2. 检查环境变量（构建时控制）
  const mockEnabled = getEnvVar('PUBLIC_MOCK_ENABLED');
  if (mockEnabled === 'false') {
    return false;
  }
  if (mockEnabled === 'true') {
    return true;
  }

  // 3. 生产环境默认禁用
  if (isProduction()) {
    return false;
  }

  // 4. 开发环境默认启用
  return true;
}

/**
 * 初始化 Mock Service Worker
 *
 * @example
 * ```ts
 * // 在应用入口调用
 * import { setupMock } from '@nexus/mock/browser';
 * import { handlers } from './mock/handlers';
 *
 * await setupMock({ handlers });
 * ```
 */
export async function setupMock(config: MockConfig = {}): Promise<SetupWorker | null> {
  // 强制输出日志，确保能看到调用
  console.log('[MSW] setupMock called', { config });

  const mergedConfig = { ...defaultConfig, ...config };

  // 检查是否应该启用
  const shouldEnable = config.enabled ?? shouldEnableMock();

  // 详细的调试信息（强制输出）
  console.log('[MSW] Mock setup check:', {
    'config.enabled': config.enabled,
    'mergedConfig.quiet': mergedConfig.quiet,
    'shouldEnableMock()': shouldEnableMock(),
    shouldEnable: shouldEnable,
    isProduction: isProduction(),
    'process.env.NODE_ENV': typeof process !== 'undefined' ? process.env?.NODE_ENV : 'N/A',
    'PUBLIC_MOCK_ENABLED (env)': getEnvVar('PUBLIC_MOCK_ENABLED'),
    'PUBLIC_MOCK_ENABLED (process.env)':
      typeof process !== 'undefined' ? process.env?.PUBLIC_MOCK_ENABLED : 'N/A',
    'localStorage mock-enabled':
      typeof localStorage !== 'undefined' ? localStorage.getItem('mock-enabled') : 'N/A',
  });

  if (!shouldEnable) {
    console.log('[MSW] Mock is disabled - shouldEnable:', shouldEnable);
    return null;
  }

  console.log('[MSW] Mock will be started, shouldEnable:', shouldEnable);

  // 如果已经初始化，直接返回
  if (worker) {
    console.log('[MSW] Worker already exists, reusing');
    return worker;
  }

  try {
    console.log('[MSW] Creating worker with handlers count:', mergedConfig.handlers.length);
    // 创建 worker
    worker = setupWorker(...mergedConfig.handlers);

    console.log('[MSW] Starting worker...');
    // 启动 worker
    await worker.start({
      serviceWorker: {
        url: mergedConfig.serviceWorkerUrl,
      },
      quiet: mergedConfig.quiet,
      onUnhandledRequest: mergedConfig.onUnhandledRequest,
    });

    console.log('[MSW] Mock server started successfully');
    return worker;
  } catch (error) {
    console.error('[MSW] Failed to start mock server:', error);
    console.error('[MSW] Error details:', error);
    return null;
  }
}

/**
 * 停止 Mock Service Worker
 */
export function stopMock(): void {
  if (worker) {
    worker.stop();
    worker = null;
    console.log('[MSW] Mock server stopped');
  }
}

/**
 * 重置所有 handlers
 */
export function resetHandlers(): void {
  worker?.resetHandlers();
}

/**
 * 添加运行时 handlers
 */
export function use(...handlers: HttpHandler[]): void {
  worker?.use(...handlers);
}

/**
 * 获取当前 worker 实例
 */
export function getWorker(): SetupWorker | null {
  return worker;
}

/**
 * 便捷方法：创建异步启动函数
 * 适用于需要在应用启动前等待 mock 就绪的场景
 *
 * @example
 * ```ts
 * import { createMockStarter } from '@nexus/mock/browser';
 * import { handlers } from './mock/handlers';
 *
 * const startMock = createMockStarter({ handlers });
 *
 * // 在 main.tsx 中
 * await startMock();
 * // 然后渲染应用
 * ```
 */
export function createMockStarter(config: MockConfig = {}) {
  let started = false;

  return async (): Promise<void> => {
    console.log('[MSW] createMockStarter called', { started, config });
    if (started) {
      console.log('[MSW] Already started, skipping');
      return;
    }
    started = true;
    console.log('[MSW] Calling setupMock with config:', config);
    await setupMock(config);
  };
}

// 重新导出类型
export type { MockConfig } from './types';
