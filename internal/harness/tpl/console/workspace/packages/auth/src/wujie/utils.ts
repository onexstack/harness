/**
 * Wujie Utilities - 微前端工具函数
 *
 * 这些函数用于检测和与 Wujie 微前端框架交互
 * 独立实现以避免依赖 @nexus/app-config 的编译问题
 */

/** Wujie 事件总线接口 */
export interface WujieBus {
  $on: (event: string, callback: (...args: unknown[]) => void) => void;
  $off: (event: string, callback?: (...args: unknown[]) => void) => void;
  $emit: (event: string, ...args: unknown[]) => void;
}

/** Wujie Props 接口 */
export interface WujieProps {
  basePath?: string;
  subPath?: string;
  [key: string]: unknown;
}

/** Wujie 实例接口 */
export interface WujieInstance {
  props: WujieProps;
  bus: WujieBus;
}

/**
 * 获取 Window 对象（安全）
 */
function getWindow(): Window | null {
  if (typeof window === 'undefined') {
    return null;
  }
  return window;
}

/**
 * 判断是否在 Wujie 环境中运行
 */
export function isInWujie(): boolean {
  const win = getWindow();
  if (!win) return false;

  return !!(win as unknown as { __POWERED_BY_WUJIE__?: boolean }).__POWERED_BY_WUJIE__;
}

/**
 * 获取 Wujie 传递的 Props
 */
export function getWujieProps<
  T extends Record<string, unknown> = Record<string, unknown>,
>(): T | null {
  const win = getWindow();
  if (!win) return null;

  const wujieInstance = (win as unknown as { $wujie?: WujieInstance }).$wujie;
  const props = wujieInstance?.props;
  if (!props) return null;

  return props as unknown as T;
}

/**
 * 获取 Wujie 事件总线
 */
export function getWujieBus(): WujieBus | null {
  const win = getWindow();
  if (!win) return null;

  const wujieInstance = (win as unknown as { $wujie?: WujieInstance }).$wujie;
  return wujieInstance?.bus ?? null;
}

/**
 * 订阅 Wujie 事件（自动处理非 Wujie 环境）
 */
export function onWujieEvent(event: string, callback: (...args: unknown[]) => void): () => void {
  const bus = getWujieBus();
  if (bus) {
    bus.$on(event, callback);
    return () => bus.$off(event, callback);
  }
  return () => {};
}

/**
 * 发送 Wujie 事件（自动处理非 Wujie 环境）
 */
export function emitWujieEvent(event: string, ...args: unknown[]): void {
  const bus = getWujieBus();
  bus?.$emit(event, ...args);
}
