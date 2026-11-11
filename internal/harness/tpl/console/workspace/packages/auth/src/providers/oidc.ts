/**
 * OIDC Auth Provider - OpenID Connect 认证提供者
 */

import {
  UserManager,
  WebStorageStateStore,
  type User as OidcUser,
  type UserManagerSettings,
} from 'oidc-client-ts';
import type {
  AuthProviderInterface,
  AuthResult,
  AuthUser,
  AuthError,
  LoginCredentials,
  OidcConfig,
} from '../types';

/**
 * OIDC Auth Provider
 */
export class OidcAuthProvider implements AuthProviderInterface {
  readonly name = 'oidc';
  private userManager: UserManager;

  constructor(config: OidcConfig) {
    this.userManager = this.createUserManager(config);
  }

  /**
   * 创建 UserManager 实例
   */
  private createUserManager(config: OidcConfig): UserManager {
    const settings: UserManagerSettings = {
      authority: config.authority,
      client_id: config.clientId,
      client_secret: config.clientSecret,
      redirect_uri: config.redirectUri,
      post_logout_redirect_uri: config.postLogoutRedirectUri || config.redirectUri,
      silent_redirect_uri: config.silentRedirectUri,
      scope: config.scope || 'openid profile email',
      response_type: config.responseType || 'code',
      automaticSilentRenew: config.automaticSilentRenew ?? true,
      silentRequestTimeoutInSeconds: config.silentRequestTimeout
        ? config.silentRequestTimeout / 1000
        : 10,
      userStore: new WebStorageStateStore({ store: window.localStorage }),
      loadUserInfo: true,
      extraQueryParams: config.extraQueryParams,
    };

    return new UserManager(settings);
  }

  /**
   * OIDC 登录（重定向方式）
   */
  async login(_credentials: LoginCredentials): Promise<AuthResult> {
    // OIDC 登录通过重定向实现，此方法会触发重定向
    await this.signinRedirect();

    // 重定向后不会执行到这里
    return {
      success: false,
      error: {
        code: 'REDIRECT',
        message: 'Redirecting to OIDC provider',
      },
    };
  }

  /**
   * 发起 OIDC 登录重定向
   */
  async signinRedirect(): Promise<void> {
    try {
      await this.userManager.signinRedirect();
    } catch (error) {
      console.error('[OidcAuthProvider] Signin redirect failed:', error);
      throw error;
    }
  }

  /**
   * 处理 OIDC 回调
   */
  async handleCallback(): Promise<AuthResult> {
    try {
      const user = await this.userManager.signinRedirectCallback();

      if (!user) {
        return {
          success: false,
          error: {
            code: 'NO_USER',
            message: 'No user returned from OIDC callback',
          },
        };
      }

      return {
        success: true,
        token: user.access_token,
        refreshToken: user.refresh_token,
        expiresIn: user.expires_in,
        user: this.mapOidcUser(user),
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
  async getUserInfo(_token: string): Promise<AuthUser> {
    const user = await this.userManager.getUser();

    if (!user) {
      throw new Error('No user found in OIDC session');
    }

    return this.mapOidcUser(user);
  }

  /**
   * 静默刷新 Token
   */
  async signinSilent(): Promise<AuthResult> {
    try {
      const user = await this.userManager.signinSilent();

      if (!user) {
        return {
          success: false,
          error: {
            code: 'SILENT_SIGNIN_FAILED',
            message: 'Silent signin failed',
          },
        };
      }

      return {
        success: true,
        token: user.access_token,
        refreshToken: user.refresh_token,
        expiresIn: user.expires_in,
        user: this.mapOidcUser(user),
      };
    } catch (error) {
      return {
        success: false,
        error: this.normalizeError(error),
      };
    }
  }

  /**
   * 刷新 Token
   */
  async refreshToken(_refreshToken: string): Promise<AuthResult> {
    return this.signinSilent();
  }

  /**
   * 登出
   */
  async logout(): Promise<void> {
    try {
      await this.userManager.signoutRedirect();
    } catch (error) {
      console.warn('[OidcAuthProvider] Signout redirect failed:', error);
      // 即使重定向失败，也清除本地状态
      await this.userManager.removeUser();
    }
  }

  /**
   * 静默登出（不重定向）
   */
  async logoutSilent(): Promise<void> {
    await this.userManager.removeUser();
  }

  /**
   * 检查是否有有效的 OIDC 会话
   */
  async checkSession(): Promise<OidcUser | null> {
    return this.userManager.getUser();
  }

  /**
   * 获取 UserManager 实例（高级用途）
   */
  getUserManager(): UserManager {
    return this.userManager;
  }

  /**
   * 映射 OIDC 用户到 AuthUser
   */
  private mapOidcUser(oidcUser: OidcUser): AuthUser {
    const profile = oidcUser.profile;

    return {
      id: profile.sub,
      username: profile.preferred_username || profile.sub,
      email: profile.email || '',
      name: profile.name || profile.preferred_username || profile.sub,
      avatar: profile.picture,
      roles: this.extractRoles(profile),
      permissions: this.extractPermissions(profile),
      metadata: {
        oidcProfile: profile,
        tokenType: oidcUser.token_type,
        scope: oidcUser.scope,
      },
    };
  }

  /**
   * 从 OIDC profile 中提取角色
   */
  private extractRoles(profile: Record<string, unknown>): string[] {
    // 尝试从常见的 claim 中提取角色
    const realmAccess = profile['realm_access'] as Record<string, unknown> | undefined;
    const rolesClaim = profile.roles || profile.role || realmAccess?.['roles'];

    if (Array.isArray(rolesClaim)) {
      return rolesClaim.filter(r => typeof r === 'string');
    }

    if (typeof rolesClaim === 'string') {
      return [rolesClaim];
    }

    return [];
  }

  /**
   * 从 OIDC profile 中提取权限
   */
  private extractPermissions(profile: Record<string, unknown>): string[] {
    const permissionsClaim =
      profile.permissions || profile.permission || profile['resource_access'];

    if (Array.isArray(permissionsClaim)) {
      return permissionsClaim.filter(p => typeof p === 'string');
    }

    if (typeof permissionsClaim === 'string') {
      return [permissionsClaim];
    }

    return [];
  }

  /**
   * 标准化错误
   */
  private normalizeError(error: unknown): AuthError {
    if (error instanceof Error) {
      // OIDC 特定错误
      if (error.message.includes('login_required')) {
        return {
          code: 'LOGIN_REQUIRED',
          message: 'Session expired, please login again',
        };
      }

      if (error.message.includes('consent_required')) {
        return {
          code: 'CONSENT_REQUIRED',
          message: 'User consent is required',
        };
      }

      return {
        code: 'OIDC_ERROR',
        message: error.message,
      };
    }

    return {
      code: 'UNKNOWN_ERROR',
      message: String(error),
    };
  }
}

/**
 * 创建 OIDC 认证提供者
 */
export function createOidcProvider(config: OidcConfig): OidcAuthProvider {
  return new OidcAuthProvider(config);
}
