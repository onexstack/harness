/**
 * 类型工具
 */

/**
 * 可空类型
 */
export type Nullable<T> = T | null;

/**
 * 可选类型
 */
export type Maybe<T> = T | undefined;

/**
 * 可空可选类型
 */
export type Nillable<T> = T | null | undefined;

/**
 * 深度 Partial
 */
export type DeepPartial<T> = T extends object
  ? {
      [P in keyof T]?: DeepPartial<T[P]>;
    }
  : T;

/**
 * 深度 Required
 */
export type DeepRequired<T> = T extends object
  ? {
      [P in keyof T]-?: DeepRequired<T[P]>;
    }
  : T;

/**
 * 深度 Readonly
 */
export type DeepReadonly<T> = T extends object
  ? {
      readonly [P in keyof T]: DeepReadonly<T[P]>;
    }
  : T;

/**
 * 排除对象的某些属性
 */
export type OmitStrict<T, K extends keyof T> = Pick<T, Exclude<keyof T, K>>;

/**
 * 只选取对象的某些属性
 */
export type PickStrict<T, K extends keyof T> = Pick<T, K>;

/**
 * 记录类型
 */
export type RecordType<K extends keyof never, V> = Record<K, V>;

/**
 * 字符串键值对
 */
export type StringRecord = Record<string, string>;

/**
 * 任意键值对
 */
export type AnyRecord = Record<string, unknown>;

/**
 * 联合类型转交叉类型
 */
export type UnionToIntersection<U> = (U extends unknown ? (k: U) => void : never) extends (
  k: infer I
) => void
  ? I
  : never;
