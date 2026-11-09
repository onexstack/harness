import type { HttpHandler } from 'msw';

/**
 * Mock 配置选项
 */
export interface MockConfig {
  /** 是否启用 Mock，默认根据环境自动判断 */
  enabled?: boolean;
  /** 自定义 handlers */
  handlers?: HttpHandler[];
  /** Service Worker 脚本路径，默认 '/mockServiceWorker.js' */
  serviceWorkerUrl?: string;
  /** 是否在控制台输出日志 */
  quiet?: boolean;
  /** 未匹配请求的处理策略: 'bypass' 放行 | 'warn' 警告 | 'error' 报错 */
  onUnhandledRequest?: 'bypass' | 'warn' | 'error';
}

/**
 * API 响应包装类型
 */
export interface ApiResponse<T = unknown> {
  code: number;
  message: string;
  data: T;
  timestamp?: number;
}

/**
 * 分页请求参数
 */
export interface PaginationParams {
  page?: number;
  pageSize?: number;
  current?: number;
  size?: number;
}

/**
 * 分页响应数据
 */
export interface PaginatedData<T> {
  list: T[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

/**
 * 用户信息
 */
export interface UserInfo {
  id: string;
  username: string;
  nickname: string;
  email: string;
  phone?: string;
  avatar?: string;
  roles: string[];
  permissions: string[];
  department?: string;
  status: 'active' | 'inactive' | 'locked';
  createdAt: string;
  updatedAt: string;
}

/**
 * 登录凭证
 */
export interface LoginCredentials {
  username: string;
  password: string;
}

/**
 * Token 信息
 */
export interface TokenInfo {
  accessToken: string;
  refreshToken?: string;
  expiresIn: number;
  tokenType: string;
}

/**
 * 登录响应
 */
export interface LoginResponse {
  token: TokenInfo;
  user: UserInfo;
}
