/**
 * @nexus/auth - Type Definitions
 * 认证模块的核心类型定义
 */

// ============================================================================
// User Types
// ============================================================================

/**
 * 用户信息
 */
export interface AuthUser {
  /** 用户唯一标识 */
  id: string;
  /** 用户名 */
  username: string;
  /** 邮箱地址 */
  email: string;
  /** 显示名称 */
  name: string;
  /** 头像 URL */
  avatar?: string;
  /** 用户角色列表 */
  roles: string[];
  /** 用户权限列表 */
  permissions?: string[];
  /** 额外的用户元数据 */
  metadata?: Record<string, unknown>;
}

// ============================================================================
// Auth State
// ============================================================================

/**
 * 认证状态
 */
export interface AuthState {
  /** 是否已认证 */
  isAuthenticated: boolean;
  /** 是否正在加载 */
  isLoading: boolean;
  /** 当前用户信息 */
  user: AuthUser | null;
  /** Access Token */
  token: string | null;
  /** Refresh Token */
  refreshToken: string | null;
  /** 认证错误 */
  error: AuthError | null;
}

/**
 * 认证错误
 */
export interface AuthError {
  /** 错误代码 */
  code: string;
  /** 错误消息 */
  message: string;
  /** 额外的错误详情 */
  details?: Record<string, unknown>;
}

// ============================================================================
// Login Credentials
// ============================================================================

/**
 * 登录凭据 - LDAP/密码登录
 */
export interface PasswordCredentials {
  type: 'password';
  username: string;
  password: string;
  /** 记住登录状态 */
  remember?: boolean;
}

/**
 * 登录凭据 - OIDC 登录
 */
export interface OidcCredentials {
  type: 'oidc';
  /** OIDC 提供商标识 */
  provider?: string;
}

/**
 * 统一的登录凭据类型
 */
export type LoginCredentials = PasswordCredentials | OidcCredentials;

// ============================================================================
// Auth Result
// ============================================================================

/**
 * 认证结果
 */
export interface AuthResult {
  /** 是否成功 */
  success: boolean;
  /** Access Token */
  token?: string;
  /** Refresh Token */
  refreshToken?: string;
  /** Token 过期时间（秒） */
  expiresIn?: number;
  /** 用户信息 */
  user?: AuthUser;
  /** 错误信息 */
  error?: AuthError;
}

// ============================================================================
// Provider Configurations
// ============================================================================

/**
 * LDAP 认证配置
 */
export interface LdapConfig {
  /** 登录 API 端点 */
  loginEndpoint: string;
  /** 获取用户信息端点 */
  userInfoEndpoint: string;
  /** 登出端点（可选） */
  logoutEndpoint?: string;
  /** Token 刷新端点（可选） */
  refreshEndpoint?: string;
  /** 请求超时时间（毫秒） */
  timeout?: number;
  /** 自定义请求头 */
  headers?: Record<string, string>;
}

/**
 * OIDC 认证配置
 */
export interface OidcConfig {
  /** OIDC 提供商 Authority URL */
  authority: string;
  /** 客户端 ID */
  clientId: string;
  /** 客户端密钥（可选，用于机密客户端） */
  clientSecret?: string;
  /** 授权回调 URI */
  redirectUri: string;
  /** 登出后重定向 URI */
  postLogoutRedirectUri?: string;
  /** 静默刷新 URI */
  silentRedirectUri?: string;
  /** 请求的 scope */
  scope?: string;
  /** 响应类型 */
  responseType?: 'code' | 'token' | 'id_token' | 'code token' | 'code id_token';
  /** 是否自动静默刷新 Token */
  automaticSilentRenew?: boolean;
  /** 静默刷新超时时间（毫秒） */
  silentRequestTimeout?: number;
  /** 是否在加载时检查会话 */
  checkSessionOnLoad?: boolean;
  /** 额外的授权参数 */
  extraQueryParams?: Record<string, string>;
}

// ============================================================================
// Auth Configuration
// ============================================================================

/**
 * 存储类型
 */
export type StorageType = 'localStorage' | 'sessionStorage' | 'memory';

/**
 * 认证提供者类型
 */
export type AuthProviderType = 'ldap' | 'oidc' | 'custom';

/**
 * 认证配置
 */
export interface AuthConfig {
  /** 认证提供者类型 */
  provider: AuthProviderType;
  /** 存储方式 */
  storage?: StorageType;
  /** 存储 key 前缀 */
  storagePrefix?: string;
  /** Token 刷新阈值（秒），在过期前多少秒刷新 */
  tokenRefreshThreshold?: number;
  /** LDAP 配置 */
  ldap?: LdapConfig;
  /** OIDC 配置 */
  oidc?: OidcConfig;
  /** 自定义认证处理器 */
  customProvider?: AuthProviderInterface;
  /** 登录成功后的回调 */
  onLoginSuccess?: (user: AuthUser, token: string) => void;
  /** 登出后的回调 */
  onLogout?: () => void;
  /** Token 刷新成功回调 */
  onTokenRefresh?: (token: string) => void;
  /** 认证错误回调 */
  onAuthError?: (error: AuthError) => void;
  /** 会话过期回调 */
  onSessionExpired?: () => void;
}

// ============================================================================
// Auth Provider Interface
// ============================================================================

/**
 * 认证提供者接口
 * 所有认证方式都需要实现此接口
 */
export interface AuthProviderInterface {
  /** 提供者名称 */
  readonly name: string;

  /**
   * 使用凭据登录
   */
  login(credentials: LoginCredentials): Promise<AuthResult>;

  /**
   * 登出
   */
  logout(): Promise<void>;

  /**
   * 刷新 Token
   */
  refreshToken?(refreshToken: string): Promise<AuthResult>;

  /**
   * 获取用户信息
   */
  getUserInfo(token: string): Promise<AuthUser>;

  /**
   * 处理 OIDC 回调（仅 OIDC 提供者需要）
   */
  handleCallback?(): Promise<AuthResult>;

  /**
   * 发起 OIDC 登录重定向（仅 OIDC 提供者需要）
   */
  signinRedirect?(): Promise<void>;

  /**
   * 静默刷新（仅 OIDC 提供者需要）
   */
  signinSilent?(): Promise<AuthResult>;
}

// ============================================================================
// Token Types
// ============================================================================

/**
 * JWT Token 载荷
 */
export interface JwtPayload {
  /** Subject (用户ID) */
  sub: string;
  /** 过期时间 (Unix timestamp) */
  exp: number;
  /** 签发时间 (Unix timestamp) */
  iat: number;
  /** 签发者 */
  iss?: string;
  /** 接收者 */
  aud?: string | string[];
  /** 用户名 */
  username?: string;
  /** 邮箱 */
  email?: string;
  /** 角色 */
  roles?: string[];
  /** 权限 */
  permissions?: string[];
  /** 其他声明 */
  [key: string]: unknown;
}

/**
 * Token 存储数据
 */
export interface TokenData {
  /** Access Token */
  accessToken: string;
  /** Refresh Token */
  refreshToken?: string;
  /** 过期时间 (Unix timestamp) */
  expiresAt?: number;
}

// ============================================================================
// Event Types
// ============================================================================

/**
 * 认证事件类型
 */
export type AuthEventType =
  | 'login'
  | 'logout'
  | 'tokenRefresh'
  | 'sessionExpired'
  | 'userUpdated'
  | 'error';

/**
 * 认证事件
 */
export interface AuthEvent {
  type: AuthEventType;
  payload?: unknown;
  timestamp: number;
}

/**
 * 认证事件监听器
 */
export type AuthEventListener = (event: AuthEvent) => void;

// ============================================================================
// Wujie Integration Types
// ============================================================================

/**
 * 微前端认证状态（用于主子应用通信）
 */
export interface WujieAuthState {
  isAuthenticated: boolean;
  user: AuthUser | null;
  token: string | null;
}

/**
 * 微前端认证 Props（主应用传递给子应用）
 */
export interface WujieAuthProps {
  authState: WujieAuthState;
}

// ============================================================================
// Component Props Types
// ============================================================================

/**
 * AuthProvider 组件 Props
 */
export interface AuthProviderProps {
  /** 子元素 */
  children: React.ReactNode;
  /** 认证配置 */
  config: AuthConfig;
  /** 是否启用微前端认证桥接 */
  enableWujieBridge?: boolean;
  /** 初始加载时显示的内容 */
  loadingFallback?: React.ReactNode;
}

/**
 * AuthGuard 组件 Props
 */
export interface AuthGuardProps {
  /** 子元素 */
  children: React.ReactNode;
  /** 未登录时重定向的路径 */
  loginPath?: string;
  /** 加载中显示的内容 */
  fallback?: React.ReactNode;
  /** 需要的角色（满足其一即可） */
  requiredRoles?: string[];
  /** 需要的权限（满足其一即可） */
  requiredPermissions?: string[];
  /** 权限不足时显示的内容 */
  forbiddenFallback?: React.ReactNode;
  /** 权限不足时重定向的路径 */
  forbiddenPath?: string;
}

/**
 * GuestGuard 组件 Props
 */
export interface GuestGuardProps {
  /** 子元素 */
  children: React.ReactNode;
  /** 已登录时重定向的路径 */
  redirectTo?: string;
}

/**
 * LoginPage 组件 Props
 */
export interface LoginPageProps {
  /** 页面标题 */
  title?: string;
  /** 副标题 */
  subtitle?: string;
  /** Logo 元素 */
  logo?: React.ReactNode;
  /** 是否显示 LDAP 登录表单 */
  showLdapLogin?: boolean;
  /** 是否显示 OIDC 登录按钮 */
  showOidcLogin?: boolean;
  /** OIDC 按钮文字 */
  oidcButtonText?: string;
  /** OIDC 按钮图标 */
  oidcButtonIcon?: React.ReactNode;
  /** 登录成功回调 */
  onSuccess?: (user: AuthUser) => void;
  /** 登录失败回调 */
  onError?: (error: AuthError) => void;
  /** 自定义背景内容 */
  backgroundContent?: React.ReactNode;
  /** 底部额外内容 */
  footer?: React.ReactNode;
  /** 自定义类名 */
  className?: string;
}
