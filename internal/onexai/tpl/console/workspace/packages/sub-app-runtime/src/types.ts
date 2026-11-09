import type { ComponentType, ReactNode } from 'react';
import type { AuthConfig } from '@nexus/auth';
import type { MenuProps } from 'antd';
import type { StoreApi } from 'zustand';

/**
 * 路由配置项
 */
export interface RouteConfig {
  /** 路由路径 */
  path: string;
  /** 页面组件（懒加载函数） */
  component?: () => Promise<{ default: ComponentType }>;
  /** 子路由 */
  children?: RouteConfig[];
  /** 是否为索引路由 */
  index?: boolean;
  /** 重定向目标 */
  redirect?: string;
  /** 路由元信息 */
  meta?: RouteMeta;
}

/**
 * 路由元信息
 */
export interface RouteMeta {
  /** 页面标题 */
  title?: string;
  /** 菜单图标（仅支持 ReactNode，即 JSX 元素，如 `<DashboardOutlined />`） */
  icon?: ReactNode;
  /** 是否在菜单中隐藏 */
  hidden?: boolean;
  /** 是否需要认证，默认为 true */
  requireAuth?: boolean;
  /** 权限标识 */
  permissions?: string[];
}

/**
 * 菜单配置项
 */
export type MenuItem = Required<MenuProps>['items'][number];

/**
 * 主题配置
 */
export interface ThemeConfig {
  /** 主色调 */
  primaryColor?: string;
  /** 边框圆角 */
  borderRadius?: number;
  /** 应用 Logo（可以是 ReactNode 或图片 URL） */
  logo?: ReactNode | string;
  /** 折叠时的 Logo */
  collapsedLogo?: ReactNode | string;
}

/**
 * 国际化配置
 */
export interface I18nConfig {
  /** 默认语言 */
  defaultLocale?: 'zh-CN' | 'en-US';
  /** 语言资源 */
  resources?: Record<string, Record<string, unknown>>;
}

/**
 * API 配置
 *
 * 与 auth 配置深度集成，Token 和 401 处理自动从 auth 推断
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
  onError?: (error: Error) => void;
}

/**
 * 布局配置
 */
export interface LayoutConfig {
  /** 完全自定义布局组件 */
  component?: ComponentType<{ children: ReactNode }>;
  /** Header 右侧额外内容 */
  headerExtra?: ReactNode;
  /** Sider 顶部内容（Logo 下方，菜单上方） */
  siderHeader?: ReactNode;
  /** Sider 底部内容（菜单下方） */
  siderFooter?: ReactNode;
  /** 是否显示 Header（仅独立运行时） */
  showHeader?: boolean;
  /** 是否显示 Sider */
  showSider?: boolean;
  /** Sider 宽度 */
  siderWidth?: number;
  /** Sider 折叠宽度 */
  siderCollapsedWidth?: number;
}

/**
 * 应用状态
 */
export interface AppState {
  /** 侧边栏折叠状态 */
  collapsed: boolean;
  /** 当前主题 */
  theme: 'light' | 'dark';
  /** 当前语言 */
  locale: 'zh-CN' | 'en-US';
}

/**
 * 应用状态 Actions
 */
export interface AppActions {
  /** 设置侧边栏折叠状态 */
  setCollapsed: (collapsed: boolean) => void;
  /** 切换侧边栏折叠状态 */
  toggleCollapsed: () => void;
  /** 设置主题 */
  setTheme: (theme: 'light' | 'dark') => void;
  /** 设置语言 */
  setLocale: (locale: 'zh-CN' | 'en-US') => void;
}

/**
 * 完整的应用 Store 类型
 */
export type AppStore = AppState & AppActions;

/**
 * App Store 类型（Zustand store）
 */
export type AppStoreApi = StoreApi<AppStore>;

/**
 * 扩展应用状态的接口（用户可扩展）
 */
// eslint-disable-next-line @typescript-eslint/no-empty-object-type
export interface ExtendedAppState {}

/**
 * 扩展 Store 的创建函数
 */
export type ExtendStoreCreator<T = ExtendedAppState> = (
  set: (partial: Partial<AppStore & T>) => void,
  get: () => AppStore & T
) => T;

/**
 * 子应用配置
 */
export interface SubAppConfig<TExtend = ExtendedAppState> {
  /** 应用名称（用于存储 key 等） */
  name: string;

  /** 路由配置 */
  routes: RouteConfig[];

  /** 菜单配置（可选，不提供则从 routes 自动生成） */
  menu?: MenuItem[];

  /** 认证配置 */
  auth: AuthConfig;

  /** 主题配置（可选） */
  theme?: ThemeConfig;

  /** 国际化配置（可选） */
  i18n?: I18nConfig;

  /** 布局配置（可选） */
  layout?: LayoutConfig;

  /** API 配置（可选） */
  api?: ApiConfig;

  /** Mock 启动函数（可选） */
  setupMock?: () => Promise<void>;

  /** 扩展应用 Store（可选） */
  extendStore?: ExtendStoreCreator<TExtend>;

  /** 登录页路径，默认 '/login' */
  loginPath?: string;

  /** 默认首页路径，默认 '/dashboard' */
  homePath?: string;
}

/**
 * 运行时内部配置（规范化后）
 */
export interface NormalizedSubAppConfig extends Omit<SubAppConfig, 'extendStore'> {
  loginPath: string;
  homePath: string;
}
