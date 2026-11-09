import { cloneDeep, get, isEqual, merge, omit, pick, set } from 'lodash-es';

export { cloneDeep, get, isEqual, merge, omit, pick, set };

/**
 * 判断是否是对象
 * @param value - 值
 * @returns 是否是对象
 */
export function isObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

/**
 * 判断对象是否为空
 * @param obj - 对象
 * @returns 是否为空
 */
export function isEmptyObject(obj: Record<string, unknown>): boolean {
  return Object.keys(obj).length === 0;
}

/**
 * 移除对象中的空值
 * @param obj - 对象
 * @returns 移除空值后的对象
 */
export function removeEmpty<T extends Record<string, unknown>>(obj: T): Partial<T> {
  return Object.fromEntries(
    Object.entries(obj).filter(
      ([_, value]) => value !== null && value !== undefined && value !== ''
    )
  ) as Partial<T>;
}

/**
 * 扁平化对象
 * @param obj - 对象
 * @param prefix - 前缀
 * @returns 扁平化后的对象
 */
export function flattenObject(obj: Record<string, unknown>, prefix = ''): Record<string, unknown> {
  return Object.keys(obj).reduce(
    (acc, key) => {
      const prefixedKey = prefix ? `${prefix}.${key}` : key;
      const value = obj[key];

      if (isObject(value)) {
        Object.assign(acc, flattenObject(value as Record<string, unknown>, prefixedKey));
      } else {
        acc[prefixedKey] = value;
      }

      return acc;
    },
    {} as Record<string, unknown>
  );
}
