import axios from 'axios';
import type {
  AxiosError,
  AxiosInstance,
  AxiosRequestConfig,
  AxiosResponse,
  InternalAxiosRequestConfig,
} from 'axios';

// Re-export axios and types
export { axios };
export type { AxiosError, AxiosInstance, AxiosRequestConfig, AxiosResponse };

/**
 * API 配置接口
 *
 * 与 sub-app-runtime 的 ApiConfig 保持一致
 */
export interface ApiConfig {
  /** OpenAPI 文档源 URL 或文件路径（用于 CLI 生成） */
  openapi?: string;

  /** API 基础 URL */
  baseURL: string;

  /** 请求超时时间（毫秒），默认 30000 */
  timeout?: number;

  /** 默认请求头 */
  headers?: Record<string, string>;

  /**
   * 自定义获取 Token 函数（可选）
   * 不提供时自动从 auth.storagePrefix 推断
   */
  getToken?: () => string | null | Promise<string | null>;

  /**
   * 自定义 401 处理函数（可选）
   * 不提供时触发 'nexus:auth:unauthorized' 事件
   */
  onUnauthorized?: () => void;

  /**
   * 全局错误处理（可选）
   */
  onError?: (error: AxiosError) => void;
}

/**
 * 应用配置接口（简化版，用于 API 客户端）
 *
 * 从 app.config 提取的必要字段
 */
export interface AppConfigForApi {
  /** 应用名称 */
  name: string;
  /** 认证配置 */
  auth: {
    /** 存储 key 前缀 */
    storagePrefix: string;
  };
  /** API 配置 */
  api?: ApiConfig;
}

/**
 * API 客户端实例接口
 */
export interface ApiClient {
  /** axios 实例 */
  instance: AxiosInstance;
  /** 获取当前配置 */
  getConfig: () => ApiConfig;
}

/**
 * 为 axios 实例设置拦截器
 *
 * @param instance - axios 实例
 * @param config - 拦截器配置
 *
 * @example
 * ```ts
 * import axios from 'axios';
 * import { setupInterceptors } from '@nexus/api-client';
 *
 * const instance = axios.create({ baseURL: '/api' });
 * setupInterceptors(instance, {
 *   getToken: () => localStorage.getItem('token'),
 *   onUnauthorized: () => window.location.href = '/login',
 * });
 * ```
 */
export function setupInterceptors(
  instance: AxiosInstance,
  config: Pick<ApiConfig, 'getToken' | 'onUnauthorized' | 'onError'>
): void {
  const { getToken, onUnauthorized, onError } = config;

  // 请求拦截器 - 添加认证 Token
  instance.interceptors.request.use(
    async (requestConfig: InternalAxiosRequestConfig) => {
      if (getToken) {
        const token = await getToken();
        if (token) {
          requestConfig.headers.set('Authorization', `Bearer ${token}`);
        }
      }
      return requestConfig;
    },
    (error: AxiosError) => Promise.reject(error)
  );

  // 响应拦截器 - 错误处理
  instance.interceptors.response.use(
    (response: AxiosResponse) => response,
    (error: AxiosError) => {
      // 401 未授权处理
      if (error.response?.status === 401) {
        if (onUnauthorized) {
          onUnauthorized();
        } else {
          // 默认触发全局事件
          window.dispatchEvent(new CustomEvent('nexus:auth:unauthorized'));
        }
      }
      // 全局错误处理
      onError?.(error);
      return Promise.reject(error);
    }
  );
}

/**
 * 从 app.config 创建 API 客户端
 *
 * 自动处理 Token 和 401，与 sub-app-runtime 深度集成
 *
 * @param appConfig - 应用配置（app.config.tsx 导出的配置）
 * @returns API 客户端对象
 *
 * @example
 * ```ts
 * // api/index.ts
 * import { createApiClientFromAppConfig } from '@nexus/api-client';
 * import appConfig from '../app.config';
 *
 * export const apiClient = createApiClientFromAppConfig(appConfig);
 * ```
 */
export function createApiClientFromAppConfig(appConfig: AppConfigForApi): ApiClient {
  const { name, auth, api } = appConfig;

  if (!api) {
    throw new Error(`[${name}] app.config 中缺少 api 配置`);
  }

  const { baseURL, timeout = 30000, headers, getToken, onUnauthorized, onError } = api;

  // 创建 axios 实例
  const instance = axios.create({
    baseURL,
    timeout,
    headers: {
      'X-App-Name': name,
      ...headers,
    },
  });

  // 设置拦截器
  setupInterceptors(instance, {
    // 如果没有自定义 getToken，自动从 auth.storagePrefix 推断
    getToken:
      getToken ??
      (() => {
        const key = `${auth.storagePrefix}_token`;
        return localStorage.getItem(key);
      }),
    onUnauthorized,
    onError,
  });

  return {
    instance,
    getConfig: () => api,
  };
}

/**
 * 创建 API 客户端实例（独立使用）
 *
 * @param config - API 配置
 * @returns API 客户端对象
 *
 * @example
 * ```ts
 * import { createApiClient } from '@nexus/api-client';
 *
 * const { instance } = createApiClient({
 *   baseURL: '/api',
 *   getToken: () => localStorage.getItem('token'),
 * });
 * ```
 */
export function createApiClient(config: ApiConfig): ApiClient {
  const { baseURL, timeout = 30000, headers, getToken, onUnauthorized, onError } = config;

  // 创建 axios 实例
  const instance = axios.create({
    baseURL,
    timeout,
    headers,
  });

  // 设置拦截器
  setupInterceptors(instance, { getToken, onUnauthorized, onError });

  return {
    instance,
    getConfig: () => config,
  };
}

// ============================================================================
// 向后兼容的导出（已废弃，将在未来版本移除）
// ============================================================================

/**
 * @deprecated 请使用 ApiConfig 代替
 */
export type ApiClientConfig = ApiConfig;

/**
 * @deprecated 请使用 setupInterceptors 代替
 */
export function setupAxiosInterceptors(
  instance: AxiosInstance,
  config: {
    getToken?: () => string | null | Promise<string | null>;
    onUnauthorized?: () => void;
    onError?: (error: AxiosError) => void;
  }
): void {
  setupInterceptors(instance, config);
}

/**
 * @deprecated 请使用 createApiClient 代替
 */
export function createAxiosInstance(config: ApiConfig): AxiosInstance {
  return createApiClient(config).instance;
}

/**
 * @deprecated 不再需要，API 配置已合并到 app.config
 */
export function defineApiConfig<T extends ApiConfig>(config: T): T {
  return config;
}
