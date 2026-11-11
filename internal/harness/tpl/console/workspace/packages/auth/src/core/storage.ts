/**
 * Token Storage - 令牌存储管理
 */

import type { StorageType, TokenData } from '../types';

/**
 * 内存存储（用于 SSR 或不需要持久化的场景）
 */
class MemoryStorage implements Storage {
  private data: Map<string, string> = new Map();

  get length(): number {
    return this.data.size;
  }

  clear(): void {
    this.data.clear();
  }

  getItem(key: string): string | null {
    return this.data.get(key) ?? null;
  }

  key(index: number): string | null {
    const keys = Array.from(this.data.keys());
    return keys[index] ?? null;
  }

  removeItem(key: string): void {
    this.data.delete(key);
  }

  setItem(key: string, value: string): void {
    this.data.set(key, value);
  }
}

/**
 * Token 存储键名
 */
const STORAGE_KEYS = {
  ACCESS_TOKEN: 'access_token',
  REFRESH_TOKEN: 'refresh_token',
  EXPIRES_AT: 'expires_at',
  USER: 'user',
} as const;

/**
 * TokenStorage - 统一的令牌存储管理
 */
export class TokenStorage {
  private storage: Storage;
  private prefix: string;

  constructor(type: StorageType = 'localStorage', prefix: string = 'nexus_auth') {
    this.prefix = prefix;
    this.storage = this.getStorage(type);
  }

  /**
   * 获取存储实例
   */
  private getStorage(type: StorageType): Storage {
    if (typeof window === 'undefined') {
      return new MemoryStorage();
    }

    switch (type) {
      case 'localStorage':
        return window.localStorage;
      case 'sessionStorage':
        return window.sessionStorage;
      case 'memory':
        return new MemoryStorage();
      default:
        return window.localStorage;
    }
  }

  /**
   * 生成带前缀的存储键
   */
  private getKey(key: string): string {
    return `${this.prefix}_${key}`;
  }

  /**
   * 保存 Token 数据
   */
  setToken(data: TokenData): void {
    this.storage.setItem(this.getKey(STORAGE_KEYS.ACCESS_TOKEN), data.accessToken);

    if (data.refreshToken) {
      this.storage.setItem(this.getKey(STORAGE_KEYS.REFRESH_TOKEN), data.refreshToken);
    }

    if (data.expiresAt) {
      this.storage.setItem(this.getKey(STORAGE_KEYS.EXPIRES_AT), String(data.expiresAt));
    }
  }

  /**
   * 获取 Access Token
   */
  getAccessToken(): string | null {
    return this.storage.getItem(this.getKey(STORAGE_KEYS.ACCESS_TOKEN));
  }

  /**
   * 获取 Refresh Token
   */
  getRefreshToken(): string | null {
    return this.storage.getItem(this.getKey(STORAGE_KEYS.REFRESH_TOKEN));
  }

  /**
   * 获取 Token 过期时间
   */
  getExpiresAt(): number | null {
    const value = this.storage.getItem(this.getKey(STORAGE_KEYS.EXPIRES_AT));
    return value ? parseInt(value, 10) : null;
  }

  /**
   * 获取完整的 Token 数据
   */
  getTokenData(): TokenData | null {
    const accessToken = this.getAccessToken();
    if (!accessToken) return null;

    return {
      accessToken,
      refreshToken: this.getRefreshToken() ?? undefined,
      expiresAt: this.getExpiresAt() ?? undefined,
    };
  }

  /**
   * 检查 Token 是否已过期
   */
  isTokenExpired(): boolean {
    const expiresAt = this.getExpiresAt();
    if (!expiresAt) return false;

    // 提前 30 秒判定为过期，预留刷新时间
    return Date.now() / 1000 > expiresAt - 30;
  }

  /**
   * 检查是否需要刷新 Token
   * @param threshold 刷新阈值（秒），默认 5 分钟
   */
  shouldRefreshToken(threshold: number = 300): boolean {
    const expiresAt = this.getExpiresAt();
    if (!expiresAt) return false;

    const now = Date.now() / 1000;
    return now > expiresAt - threshold && now < expiresAt;
  }

  /**
   * 保存用户信息
   */
  setUser(user: unknown): void {
    this.storage.setItem(this.getKey(STORAGE_KEYS.USER), JSON.stringify(user));
  }

  /**
   * 获取用户信息
   */
  getUser<T>(): T | null {
    const value = this.storage.getItem(this.getKey(STORAGE_KEYS.USER));
    if (!value) return null;

    try {
      return JSON.parse(value) as T;
    } catch {
      return null;
    }
  }

  /**
   * 清除所有认证数据
   */
  clear(): void {
    Object.values(STORAGE_KEYS).forEach(key => {
      this.storage.removeItem(this.getKey(key));
    });
  }

  /**
   * 清除 Token（保留用户信息）
   */
  clearTokens(): void {
    this.storage.removeItem(this.getKey(STORAGE_KEYS.ACCESS_TOKEN));
    this.storage.removeItem(this.getKey(STORAGE_KEYS.REFRESH_TOKEN));
    this.storage.removeItem(this.getKey(STORAGE_KEYS.EXPIRES_AT));
  }
}

/**
 * 创建 TokenStorage 实例
 */
export function createTokenStorage(
  type: StorageType = 'localStorage',
  prefix: string = 'nexus_auth'
): TokenStorage {
  return new TokenStorage(type, prefix);
}
