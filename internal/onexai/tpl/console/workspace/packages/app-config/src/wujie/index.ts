import type { ReactNode } from 'react';
import { createRoot, type Root } from 'react-dom/client';

/**
 * 微前端入口配置选项
 */
export interface WujieEntryOptions {
  /** 根元素 ID，默认 'root' */
  rootId?: string;
  /** 渲染的 React 组件 */
  render: () => ReactNode;
  /** 挂载前的回调 */
  onMount?: () => void;
  /** 卸载后的回调 */
  onUnmount?: () => void;
  /**
   * Mock 启动函数
   * 传入后会在渲染前等待 mock 启动完成
   *
   * @example
   * ```ts
   * import { createMockStarter } from '@nexus/mock/browser';
   * import { handlers } from './mock/handlers';
   *
   * createWujieEntry({
   *   render: () => <App />,
   *   setupMock: createMockStarter({ handlers }),
   * });
   * ```
   */
  setupMock?: () => Promise<void>;
}

/**
 * 创建微前端应用入口
 *
 * 自动处理 Wujie 生命周期，支持独立运行和嵌入运行两种模式
 *
 * @example
 * // main.tsx - 基础用法
 * import { createWujieEntry } from '@nexus/app-config/wujie';
 * import { App } from './App';
 * import './styles/index.scss';
 *
 * createWujieEntry({
 *   render: () => <App />,
 * });
 *
 * @example
 * // main.tsx - 启用 Mock
 * import { createWujieEntry } from '@nexus/app-config/wujie';
 * import { createMockStarter } from '@nexus/mock/browser';
 * import { handlers } from './mock/handlers';
 * import { App } from './App';
 *
 * createWujieEntry({
 *   render: () => <App />,
 *   setupMock: createMockStarter({ handlers }),
 * });
 */
export function createWujieEntry(options: WujieEntryOptions): void {
  const { rootId = 'root', render, onMount, onUnmount, setupMock } = options;

  let root: Root | null = null;

  async function mount() {
    const container = document.getElementById(rootId);
    if (!container) {
      console.error(`[Wujie Entry] Container element with id "${rootId}" not found`);
      return;
    }

    // 启动 Mock（如果配置了）
    if (setupMock) {
      try {
        await setupMock();
      } catch (error) {
        console.error('[Wujie Entry] Failed to setup mock:', error);
      }
    }

    onMount?.();
    root = createRoot(container);
    root.render(render());
  }

  function unmount() {
    root?.unmount();
    root = null;
    onUnmount?.();
  }

  // 如果在 Wujie 环境中运行，注册生命周期钩子
  if (window.__POWERED_BY_WUJIE__) {
    window.__WUJIE_MOUNT = mount;
    window.__WUJIE_UNMOUNT = unmount;
  } else {
    // 独立运行，直接挂载
    mount();
  }
}

/**
 * 判断是否在 Wujie 环境中运行
 */
export function isInWujie(): boolean {
  return !!window.__POWERED_BY_WUJIE__;
}

/**
 * 获取 Wujie 传递的 Props
 */
export function getWujieProps<
  T extends Record<string, unknown> = Record<string, unknown>,
>(): T | null {
  const props = window.$wujie?.props;
  if (!props) return null;
  return props as unknown as T;
}

/**
 * 获取 Wujie 事件总线
 */
export function getWujieBus() {
  return window.$wujie?.bus || null;
}

/**
 * 获取子应用的路由信息
 */
export function getWujieRouteInfo(): { basePath: string; subPath: string } {
  const props = getWujieProps();
  return {
    basePath: (props?.basePath as string) || '',
    subPath: (props?.subPath as string) || '/',
  };
}

/**
 * 应用配置信息（由主应用传递）
 */
export interface AppConfigInfo {
  name: string;
  title: string;
  icon?: string;
  description?: string;
  category?: string;
  subCategory?: string;
}

/**
 * 获取主应用传递的应用配置信息
 * 用于子应用动态显示对应的应用名称等信息
 */
export function getWujieAppConfig(): AppConfigInfo | null {
  const props = getWujieProps();
  const appConfig = props?.appConfig as AppConfigInfo | undefined;
  return appConfig || null;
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
