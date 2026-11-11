/**
 * Wujie 微前端全局类型声明
 */
interface WujieBus {
  $on: (event: string, callback: (...args: unknown[]) => void) => void;
  $off: (event: string, callback?: (...args: unknown[]) => void) => void;
  $emit: (event: string, ...args: unknown[]) => void;
}

interface WujieProps {
  props?: Record<string, unknown>;
  bus?: WujieBus;
}

declare global {
  interface Window {
    /** Wujie 微前端标识 */
    __POWERED_BY_WUJIE__?: boolean;
    /** Wujie 挂载函数 */
    __WUJIE_MOUNT?: () => void | Promise<void>;
    /** Wujie 卸载函数 */
    __WUJIE_UNMOUNT?: () => void;
    /** Wujie 实例 */
    $wujie?: WujieProps;
  }
}

export {};
