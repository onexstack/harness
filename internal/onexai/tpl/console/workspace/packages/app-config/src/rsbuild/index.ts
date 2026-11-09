import { defineConfig, loadEnv, type RsbuildConfig, type ServerConfig } from '@rsbuild/core';
import { pluginEslint } from '@rsbuild/plugin-eslint';
import { pluginReact } from '@rsbuild/plugin-react';
import { pluginSass } from '@rsbuild/plugin-sass';

/**
 * 应用类型
 */
export type AppType = 'main' | 'sub';

/**
 * Rsbuild 配置选项
 */
export interface RsbuildConfigOptions {
  /** 应用类型：main 为主应用，sub 为子应用 */
  type?: AppType;
  /** HTML 标题 */
  title?: string;
  /** 开发服务器端口 */
  port?: number;
  /** favicon 路径 */
  favicon?: string;
  /** API 代理配置 */
  proxy?: ServerConfig['proxy'];
  /** 自定义插件 */
  plugins?: RsbuildConfig['plugins'];
  /** 额外的 Rsbuild 配置，会深度合并 */
  extends?: RsbuildConfig;
}

/**
 * 默认配置
 */
const defaults: Required<Pick<RsbuildConfigOptions, 'type' | 'title' | 'port'>> = {
  type: 'sub',
  title: 'Nexus App',
  port: 3001,
};

/**
 * 创建 Rsbuild 配置
 *
 * @example
 * // 主应用
 * export default createRsbuildConfig({
 *   type: 'main',
 *   title: 'Nexus Platform',
 *   port: 3000,
 *   favicon: './public/favicon.ico',
 *   proxy: {
 *     '/api': {
 *       target: 'http://localhost:8080',
 *       changeOrigin: true,
 *     },
 *   },
 * });
 *
 * @example
 * // 子应用
 * export default createRsbuildConfig({
 *   type: 'sub',
 *   title: 'My Sub App',
 *   port: 3002,
 * });
 */
export function createRsbuildConfig(options: RsbuildConfigOptions = {}): RsbuildConfig {
  const {
    type,
    title,
    port,
    favicon,
    proxy,
    plugins = [],
    extends: extendConfig,
  } = {
    ...defaults,
    ...options,
  };

  const isMain = type === 'main';

  // 使用 Rsbuild 的 loadEnv API 加载环境变量
  // 根据官方文档：https://rsbuild.rs/guide/advanced/env-vars#manually-load-env
  // loadEnv 会自动从 process.cwd() 读取 .env 文件
  // 返回的 publicVars 格式为 { 'process.env.PUBLIC_XXX': JSON.stringify(value) }
  // 可以直接用于 source.define 配置
  const { publicVars } = loadEnv({
    prefixes: ['PUBLIC_'],
  });

  // 合并环境变量定义
  // publicVars 已经包含了所有 PUBLIC_ 前缀的变量，格式正确，可以直接使用
  // 同时确保 NODE_ENV 正确注入（Rsbuild 标准方式）
  const envVars: Record<string, string> = {
    ...publicVars,
    // 确保 NODE_ENV 正确注入（Rsbuild 标准方式）
    'process.env.NODE_ENV': JSON.stringify(process.env.NODE_ENV || 'development'),
  };

  // 基础配置
  const baseConfig = defineConfig({
    plugins: [
      pluginReact({
        // Ensure React is properly imported for @ant-design/icons compatibility
        swcReactOptions: {
          runtime: 'automatic',
          importSource: 'react',
        },
      }),
      pluginSass(),
      pluginEslint({
        eslintPluginOptions: {
          cwd: process.cwd(),
          configType: 'flat',
        },
      }),
      ...plugins,
    ],
    source: {
      entry: {
        index: './src/main.tsx',
      },
      // 注入环境变量到代码中（Rsbuild 需要显式配置）
      // 仅注入到 process.env（Rsbuild 标准方式，不使用 import.meta.env）
      // 仅注入 PUBLIC_ 前缀的环境变量（Rsbuild 推荐）
      define: envVars,
    },
    resolve: {
      alias: {
        '@': './src',
      },
    },
    html: {
      title,
      ...(favicon && { favicon }),
    },
    output: {
      assetPrefix: '/',
    },
    server: {
      port,
      // 子应用需要跨域配置（微前端必需）
      ...(!isMain && {
        headers: {
          'Access-Control-Allow-Origin': '*',
          'Access-Control-Allow-Methods': 'GET, POST, PUT, DELETE, OPTIONS',
          'Access-Control-Allow-Headers': 'Content-Type, Authorization',
        },
      }),
      // 主应用可能需要代理配置
      ...(proxy && { proxy }),
    },
    tools: {
      postcss: {
        postcssOptions: {
          plugins: [['@tailwindcss/postcss'], ['autoprefixer']],
        },
      },
    },
  });

  // 如果有扩展配置，进行深度合并
  if (extendConfig) {
    return mergeConfig(baseConfig, extendConfig);
  }

  return baseConfig;
}

/**
 * 深度合并两个配置对象
 */
function mergeConfig(base: RsbuildConfig, extend: RsbuildConfig): RsbuildConfig {
  const result = { ...base };

  for (const key of Object.keys(extend) as (keyof RsbuildConfig)[]) {
    const baseValue = base[key];
    const extendValue = extend[key];

    if (extendValue === undefined) {
      continue;
    }

    if (Array.isArray(extendValue)) {
      // 数组直接合并
      result[key] = [...(Array.isArray(baseValue) ? baseValue : []), ...extendValue] as never;
    } else if (typeof extendValue === 'object' && extendValue !== null) {
      // 对象深度合并
      result[key] = mergeConfig(
        (baseValue as RsbuildConfig) || {},
        extendValue as RsbuildConfig
      ) as never;
    } else {
      // 基础类型直接覆盖
      result[key] = extendValue as never;
    }
  }

  return result;
}

// 重新导出类型和工具
export { defineConfig } from '@rsbuild/core';
export { pluginEslint } from '@rsbuild/plugin-eslint';
export { pluginReact } from '@rsbuild/plugin-react';
export { pluginSass } from '@rsbuild/plugin-sass';
export type { RsbuildConfig } from '@rsbuild/core';
