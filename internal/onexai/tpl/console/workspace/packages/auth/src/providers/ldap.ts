/**
 * LDAP Auth Provider - LDAP/密码认证提供者
 */

import type {
  AuthProviderInterface,
  AuthResult,
  AuthUser,
  AuthError,
  LoginCredentials,
  LdapConfig,
  PasswordCredentials,
} from '../types';

/**
 * LDAP 登录响应
 */
interface LdapLoginResponse {
  token: string;
  refreshToken?: string;
  expiresIn?: number;
  user?: AuthUser;
}

/**
 * LDAP 用户信息响应
 */
interface LdapUserInfoResponse {
  id: string;
  username: string;
  email: string;
  name: string;
  avatar?: string;
  roles: string[];
  permissions?: string[];
  [key: string]: unknown;
}

/**
 * LDAP Auth Provider
 */
export class LdapAuthProvider implements AuthProviderInterface {
  readonly name = 'ldap';
  private config: LdapConfig;

  constructor(config: LdapConfig) {
    this.config = config;
  }

  /**
   * LDAP 登录
   */
  async login(credentials: LoginCredentials): Promise<AuthResult> {
    if (credentials.type !== 'password') {
      return {
        success: false,
        error: {
          code: 'INVALID_CREDENTIALS_TYPE',
          message: 'LDAP provider only supports password credentials',
        },
      };
    }

    const { username, password } = credentials as PasswordCredentials;

    try {
      const response = await this.request<LdapLoginResponse>(this.config.loginEndpoint, {
        method: 'POST',
        body: JSON.stringify({ username, password }),
      });

      if (!response.token) {
        return {
          success: false,
          error: {
            code: 'NO_TOKEN',
            message: 'Server did not return a token',
          },
        };
      }

      return {
        success: true,
        token: response.token,
        refreshToken: response.refreshToken,
        expiresIn: response.expiresIn,
        user: response.user,
      };
    } catch (error) {
      return {
        success: false,
        error: this.normalizeError(error),
      };
    }
  }

  /**
   * 获取用户信息
   */
  async getUserInfo(token: string): Promise<AuthUser> {
    const response = await this.request<LdapUserInfoResponse>(this.config.userInfoEndpoint, {
      method: 'GET',
      headers: {
        Authorization: `Bearer ${token}`,
      },
    });

    return {
      id: response.id,
      username: response.username,
      email: response.email,
      name: response.name,
      avatar: response.avatar,
      roles: response.roles || [],
      permissions: response.permissions,
      metadata: this.extractMetadata(response),
    };
  }

  /**
   * 刷新 Token
   */
  async refreshToken(refreshToken: string): Promise<AuthResult> {
    if (!this.config.refreshEndpoint) {
      return {
        success: false,
        error: {
          code: 'REFRESH_NOT_SUPPORTED',
          message: 'Token refresh is not configured',
        },
      };
    }

    try {
      const response = await this.request<LdapLoginResponse>(this.config.refreshEndpoint, {
        method: 'POST',
        body: JSON.stringify({ refreshToken }),
      });

      if (!response.token) {
        return {
          success: false,
          error: {
            code: 'NO_TOKEN',
            message: 'Server did not return a token',
          },
        };
      }

      return {
        success: true,
        token: response.token,
        refreshToken: response.refreshToken,
        expiresIn: response.expiresIn,
      };
    } catch (error) {
      return {
        success: false,
        error: this.normalizeError(error),
      };
    }
  }

  /**
   * 登出
   */
  async logout(): Promise<void> {
    if (!this.config.logoutEndpoint) {
      return;
    }

    try {
      await this.request(this.config.logoutEndpoint, {
        method: 'POST',
      });
    } catch (error) {
      console.warn('[LdapAuthProvider] Logout failed:', error);
    }
  }

  /**
   * 发送 HTTP 请求
   */
  private async request<T>(endpoint: string, options: RequestInit = {}): Promise<T> {
    const { timeout = 30000, headers: configHeaders = {} } = this.config;

    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), timeout);

    try {
      const response = await fetch(endpoint, {
        ...options,
        headers: {
          'Content-Type': 'application/json',
          ...configHeaders,
          ...options.headers,
        },
        signal: controller.signal,
      });

      if (!response.ok) {
        const errorData = await response.json().catch(() => ({}));
        const error: AuthError = {
          code: errorData.code || `HTTP_${response.status}`,
          message: errorData.message || response.statusText || 'Request failed',
          details: errorData,
        };
        throw error;
      }

      return await response.json();
    } finally {
      clearTimeout(timeoutId);
    }
  }

  /**
   * 提取额外的用户元数据
   */
  private extractMetadata(response: LdapUserInfoResponse): Record<string, unknown> {
    const knownKeys = ['id', 'username', 'email', 'name', 'avatar', 'roles', 'permissions'];
    const metadata: Record<string, unknown> = {};

    for (const [key, value] of Object.entries(response)) {
      if (!knownKeys.includes(key)) {
        metadata[key] = value;
      }
    }

    return metadata;
  }

  /**
   * 标准化错误
   */
  private normalizeError(error: unknown): AuthError {
    if (error instanceof Error) {
      if (error.name === 'AbortError') {
        return {
          code: 'TIMEOUT',
          message: 'Request timed out',
        };
      }
      return {
        code: 'NETWORK_ERROR',
        message: error.message,
      };
    }

    if (typeof error === 'object' && error !== null && 'code' in error) {
      return error as AuthError;
    }

    return {
      code: 'UNKNOWN_ERROR',
      message: String(error),
    };
  }
}

/**
 * 创建 LDAP 认证提供者
 */
export function createLdapProvider(config: LdapConfig): LdapAuthProvider {
  return new LdapAuthProvider(config);
}
