/**
 * AuthClient - 认证核心客户端
 * 管理认证状态、Token 刷新、事件分发等
 */

import type {
  AuthConfig,
  AuthState,
  AuthResult,
  AuthError,
  AuthUser,
  LoginCredentials,
  AuthProviderInterface,
  AuthEvent,
  AuthEventType,
  AuthEventListener,
} from '../types';
import { TokenStorage } from './storage';
import { isTokenExpired, getTokenExpiration, parseJwtPayload } from './token';
import { LdapAuthProvider } from '../providers/ldap';
import { OidcAuthProvider } from '../providers/oidc';

/**
 * 初始认证状态
 */
const INITIAL_STATE: AuthState = {
  isAuthenticated: false,
  isLoading: true,
  user: null,
  token: null,
  refreshToken: null,
  error: null,
};

/**
 * AuthClient - 认证客户端
 */
export class AuthClient {
  private config: AuthConfig;
  private provider: AuthProviderInterface;
  private storage: TokenStorage;
  private state: AuthState;
  private stateListeners: Set<(state: AuthState) => void> = new Set();
  private eventListeners: Map<AuthEventType, Set<AuthEventListener>> = new Map();
  private refreshTimer?: ReturnType<typeof setTimeout>;
  private isRefreshing: boolean = false;

  constructor(config: AuthConfig) {
    this.config = config;
    this.storage = new TokenStorage(config.storage ?? 'localStorage', config.storagePrefix);
    this.provider = this.createProvider(config);
    this.state = { ...INITIAL_STATE };
  }

  /**
   * 创建认证提供者
   */
  private createProvider(config: AuthConfig): AuthProviderInterface {
    switch (config.provider) {
      case 'ldap':
        if (!config.ldap) {
          throw new Error('[AuthClient] LDAP config is required for ldap provider');
        }
        return new LdapAuthProvider(config.ldap);

      case 'oidc':
        if (!config.oidc) {
          throw new Error('[AuthClient] OIDC config is required for oidc provider');
        }
        return new OidcAuthProvider(config.oidc);

      case 'custom':
        if (!config.customProvider) {
          throw new Error('[AuthClient] Custom provider is required for custom provider type');
        }
        return config.customProvider;

      default:
        throw new Error(`[AuthClient] Unknown provider type: ${config.provider}`);
    }
  }

  /**
   * 初始化 - 检查并恢复会话
   */
  async initialize(): Promise<void> {
    const token = this.storage.getAccessToken();

    if (!token) {
      this.updateState({ isLoading: false });
      return;
    }

    // 检查 Token 是否过期
    if (isTokenExpired(token)) {
      // 尝试使用 Refresh Token 刷新
      const refreshToken = this.storage.getRefreshToken();
      if (refreshToken && this.provider.refreshToken) {
        try {
          await this.refreshAccessToken();
          return;
        } catch {
          // 刷新失败，清除存储
          this.storage.clear();
          this.updateState({ isLoading: false });
          return;
        }
      }

      // 没有 Refresh Token，清除存储
      this.storage.clear();
      this.updateState({ isLoading: false });
      return;
    }

    // Token 有效，获取用户信息
    try {
      const user = await this.provider.getUserInfo(token);
      const cachedUser = this.storage.getUser<AuthUser>();

      this.updateState({
        isAuthenticated: true,
        isLoading: false,
        user: user || cachedUser,
        token,
        refreshToken: this.storage.getRefreshToken(),
        error: null,
      });

      // 设置 Token 刷新定时器
      this.setupRefreshTimer();
    } catch (error) {
      console.warn('[AuthClient] Failed to get user info:', error);
      // 获取用户信息失败，但 Token 可能仍然有效
      const cachedUser = this.storage.getUser<AuthUser>();
      if (cachedUser) {
        this.updateState({
          isAuthenticated: true,
          isLoading: false,
          user: cachedUser,
          token,
          refreshToken: this.storage.getRefreshToken(),
          error: null,
        });
        this.setupRefreshTimer();
      } else {
        this.storage.clear();
        this.updateState({ isLoading: false });
      }
    }
  }

  /**
   * 使用凭据登录
   */
  async login(credentials: LoginCredentials): Promise<AuthResult> {
    this.updateState({ isLoading: true, error: null });

    try {
      const result = await this.provider.login(credentials);

      if (result.success && result.token) {
        // 保存 Token
        this.storage.setToken({
          accessToken: result.token,
          refreshToken: result.refreshToken,
          expiresAt: result.expiresIn
            ? Math.floor(Date.now() / 1000) + result.expiresIn
            : (getTokenExpiration(result.token) ?? undefined),
        });

        // 获取用户信息
        let user = result.user;
        if (!user) {
          try {
            user = await this.provider.getUserInfo(result.token);
          } catch {
            // 尝试从 Token 解析用户信息
            const payload = parseJwtPayload(result.token);
            if (payload) {
              user = {
                id: payload.sub,
                username: payload.username || payload.sub,
                email: payload.email || '',
                name: (payload.name as string) || payload.username || payload.sub,
                roles: payload.roles || [],
                permissions: payload.permissions,
              };
            }
          }
        }

        if (user) {
          this.storage.setUser(user);
        }

        this.updateState({
          isAuthenticated: true,
          isLoading: false,
          user: user ?? null,
          token: result.token,
          refreshToken: result.refreshToken ?? null,
          error: null,
        });

        // 设置刷新定时器
        this.setupRefreshTimer();

        // 触发回调和事件
        if (user) {
          this.config.onLoginSuccess?.(user, result.token);
        }
        this.emitEvent('login', { user, token: result.token });

        return result;
      }

      // 登录失败
      const error = result.error || { code: 'LOGIN_FAILED', message: 'Login failed' };
      this.updateState({
        isLoading: false,
        error,
      });
      this.config.onAuthError?.(error);
      this.emitEvent('error', error);

      return result;
    } catch (err) {
      const error = this.normalizeError(err);
      this.updateState({
        isLoading: false,
        error,
      });
      this.config.onAuthError?.(error);
      this.emitEvent('error', error);
      throw error;
    }
  }

  /**
   * OIDC 登录重定向
   */
  async loginWithOidc(): Promise<void> {
    if (!this.provider.signinRedirect) {
      throw new Error('[AuthClient] OIDC login is not supported by current provider');
    }

    await this.provider.signinRedirect();
  }

  /**
   * 处理 OIDC 回调
   */
  async handleOidcCallback(): Promise<AuthResult> {
    if (!this.provider.handleCallback) {
      throw new Error('[AuthClient] OIDC callback is not supported by current provider');
    }

    this.updateState({ isLoading: true, error: null });

    try {
      const result = await this.provider.handleCallback();

      if (result.success && result.token) {
        // 保存 Token
        this.storage.setToken({
          accessToken: result.token,
          refreshToken: result.refreshToken,
          expiresAt: result.expiresIn
            ? Math.floor(Date.now() / 1000) + result.expiresIn
            : (getTokenExpiration(result.token) ?? undefined),
        });

        // 获取用户信息
        const user = result.user || (await this.provider.getUserInfo(result.token));
        if (user) {
          this.storage.setUser(user);
        }

        this.updateState({
          isAuthenticated: true,
          isLoading: false,
          user,
          token: result.token,
          refreshToken: result.refreshToken ?? null,
          error: null,
        });

        this.setupRefreshTimer();

        if (user) {
          this.config.onLoginSuccess?.(user, result.token);
        }
        this.emitEvent('login', { user, token: result.token });

        return result;
      }

      const error = result.error || {
        code: 'OIDC_CALLBACK_FAILED',
        message: 'OIDC callback failed',
      };
      this.updateState({ isLoading: false, error });
      this.config.onAuthError?.(error);

      return result;
    } catch (err) {
      const error = this.normalizeError(err);
      this.updateState({ isLoading: false, error });
      this.config.onAuthError?.(error);
      throw error;
    }
  }

  /**
   * 登出
   */
  async logout(): Promise<void> {
    this.clearRefreshTimer();

    try {
      await this.provider.logout();
    } catch (error) {
      console.warn('[AuthClient] Logout request failed:', error);
    }

    this.storage.clear();
    this.updateState({
      isAuthenticated: false,
      isLoading: false,
      user: null,
      token: null,
      refreshToken: null,
      error: null,
    });

    this.config.onLogout?.();
    this.emitEvent('logout', null);
  }

  /**
   * 刷新 Access Token
   */
  async refreshAccessToken(): Promise<AuthResult> {
    if (this.isRefreshing) {
      // 等待正在进行的刷新
      return new Promise(resolve => {
        const unsubscribe = this.subscribe(state => {
          if (!this.isRefreshing) {
            unsubscribe();
            resolve({
              success: state.isAuthenticated,
              token: state.token ?? undefined,
              refreshToken: state.refreshToken ?? undefined,
            });
          }
        });
      });
    }

    const refreshToken = this.storage.getRefreshToken();
    if (!refreshToken || !this.provider.refreshToken) {
      const error: AuthError = { code: 'NO_REFRESH_TOKEN', message: 'No refresh token available' };
      this.config.onSessionExpired?.();
      this.emitEvent('sessionExpired', null);
      return { success: false, error };
    }

    this.isRefreshing = true;

    try {
      const result = await this.provider.refreshToken(refreshToken);

      if (result.success && result.token) {
        this.storage.setToken({
          accessToken: result.token,
          refreshToken: result.refreshToken,
          expiresAt: result.expiresIn
            ? Math.floor(Date.now() / 1000) + result.expiresIn
            : (getTokenExpiration(result.token) ?? undefined),
        });

        this.updateState({
          token: result.token,
          refreshToken: result.refreshToken ?? this.state.refreshToken,
        });

        this.setupRefreshTimer();
        this.config.onTokenRefresh?.(result.token);
        this.emitEvent('tokenRefresh', { token: result.token });

        return result;
      }

      // 刷新失败
      this.config.onSessionExpired?.();
      this.emitEvent('sessionExpired', null);
      await this.logout();

      return result;
    } catch (err) {
      const error = this.normalizeError(err);
      this.config.onSessionExpired?.();
      this.emitEvent('sessionExpired', null);
      await this.logout();
      throw error;
    } finally {
      this.isRefreshing = false;
    }
  }

  /**
   * 设置 Token 刷新定时器
   */
  private setupRefreshTimer(): void {
    this.clearRefreshTimer();

    const threshold = this.config.tokenRefreshThreshold ?? 300; // 默认 5 分钟
    const expiresAt = this.storage.getExpiresAt();

    if (!expiresAt) return;

    const now = Math.floor(Date.now() / 1000);
    const refreshAt = expiresAt - threshold;
    const delay = (refreshAt - now) * 1000;

    if (delay <= 0) {
      // 已经需要刷新
      this.refreshAccessToken().catch(console.error);
      return;
    }

    this.refreshTimer = setTimeout(() => {
      this.refreshAccessToken().catch(console.error);
    }, delay);
  }

  /**
   * 清除刷新定时器
   */
  private clearRefreshTimer(): void {
    if (this.refreshTimer) {
      clearTimeout(this.refreshTimer);
      this.refreshTimer = undefined;
    }
  }

  /**
   * 更新状态
   */
  private updateState(partial: Partial<AuthState>): void {
    this.state = { ...this.state, ...partial };
    this.stateListeners.forEach(listener => listener(this.state));
  }

  /**
   * 订阅状态变化
   */
  subscribe(listener: (state: AuthState) => void): () => void {
    this.stateListeners.add(listener);
    return () => this.stateListeners.delete(listener);
  }

  /**
   * 获取当前状态
   */
  getState(): AuthState {
    return this.state;
  }

  /**
   * 获取当前用户
   */
  getUser(): AuthUser | null {
    return this.state.user;
  }

  /**
   * 获取当前 Token
   */
  getToken(): string | null {
    return this.state.token;
  }

  /**
   * 检查是否已认证
   */
  isAuthenticated(): boolean {
    return this.state.isAuthenticated;
  }

  /**
   * 手动设置认证状态（用于微前端场景）
   */
  setAuthState(state: Partial<AuthState>): void {
    this.updateState(state);
  }

  /**
   * 添加事件监听器
   */
  on(event: AuthEventType, listener: AuthEventListener): () => void {
    if (!this.eventListeners.has(event)) {
      this.eventListeners.set(event, new Set());
    }
    this.eventListeners.get(event)!.add(listener);
    return () => this.eventListeners.get(event)?.delete(listener);
  }

  /**
   * 移除事件监听器
   */
  off(event: AuthEventType, listener: AuthEventListener): void {
    this.eventListeners.get(event)?.delete(listener);
  }

  /**
   * 触发事件
   */
  private emitEvent(type: AuthEventType, payload: unknown): void {
    const event: AuthEvent = {
      type,
      payload,
      timestamp: Date.now(),
    };

    this.eventListeners.get(type)?.forEach(listener => {
      try {
        listener(event);
      } catch (error) {
        console.error('[AuthClient] Event listener error:', error);
      }
    });
  }

  /**
   * 标准化错误
   */
  private normalizeError(error: unknown): AuthError {
    if (typeof error === 'object' && error !== null) {
      const err = error as Record<string, unknown>;
      if (
        'code' in err &&
        'message' in err &&
        typeof err.code === 'string' &&
        typeof err.message === 'string'
      ) {
        return {
          code: err.code,
          message: err.message,
          details: err.details as Record<string, unknown> | undefined,
        };
      }
      if (error instanceof Error) {
        return {
          code: 'UNKNOWN_ERROR',
          message: error.message,
        };
      }
    }

    return {
      code: 'UNKNOWN_ERROR',
      message: String(error),
    };
  }

  /**
   * 销毁客户端
   */
  destroy(): void {
    this.clearRefreshTimer();
    this.stateListeners.clear();
    this.eventListeners.clear();
  }
}

/**
 * 创建 AuthClient 实例
 */
export function createAuthClient(config: AuthConfig): AuthClient {
  return new AuthClient(config);
}
