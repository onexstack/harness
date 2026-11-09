/**
 * 本地存储工具
 */

interface StorageOptions {
  prefix?: string;
  expire?: number; // 过期时间（毫秒）
}

interface StorageData<T> {
  value: T;
  expire: number | null;
  createTime: number;
}

const DEFAULT_PREFIX = 'nexus_';

/**
 * 创建存储工具
 * @param storage - 存储对象 (localStorage 或 sessionStorage)
 * @param defaultOptions - 默认选项
 */
function createStorage(storage: Storage, defaultOptions: StorageOptions = {}) {
  const prefix = defaultOptions.prefix ?? DEFAULT_PREFIX;

  return {
    /**
     * 设置存储
     * @param key - 键名
     * @param value - 值
     * @param options - 选项
     */
    set<T>(key: string, value: T, options?: StorageOptions): void {
      const fullKey = prefix + key;
      const expire = options?.expire ?? defaultOptions.expire ?? null;

      const data: StorageData<T> = {
        value,
        expire: expire ? Date.now() + expire : null,
        createTime: Date.now(),
      };

      storage.setItem(fullKey, JSON.stringify(data));
    },

    /**
     * 获取存储
     * @param key - 键名
     * @param defaultValue - 默认值
     * @returns 存储的值
     */
    get<T>(key: string, defaultValue?: T): T | undefined {
      const fullKey = prefix + key;
      const item = storage.getItem(fullKey);

      if (!item) {
        return defaultValue;
      }

      try {
        const data: StorageData<T> = JSON.parse(item);

        // 检查是否过期
        if (data.expire && data.expire < Date.now()) {
          this.remove(key);
          return defaultValue;
        }

        return data.value;
      } catch {
        return defaultValue;
      }
    },

    /**
     * 移除存储
     * @param key - 键名
     */
    remove(key: string): void {
      const fullKey = prefix + key;
      storage.removeItem(fullKey);
    },

    /**
     * 清空所有存储（仅清空带前缀的）
     */
    clear(): void {
      const keys = Object.keys(storage);
      keys.forEach(key => {
        if (key.startsWith(prefix)) {
          storage.removeItem(key);
        }
      });
    },

    /**
     * 获取所有键
     * @returns 键名数组
     */
    keys(): string[] {
      const keys = Object.keys(storage);
      return keys.filter(key => key.startsWith(prefix)).map(key => key.slice(prefix.length));
    },
  };
}

/**
 * localStorage 工具
 */
export const local = createStorage(
  typeof window !== 'undefined' ? window.localStorage : ({} as Storage)
);

/**
 * sessionStorage 工具
 */
export const session = createStorage(
  typeof window !== 'undefined' ? window.sessionStorage : ({} as Storage)
);
