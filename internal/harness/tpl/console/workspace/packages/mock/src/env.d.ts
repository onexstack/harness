/**
 * 环境变量类型定义
 *
 * 注意：本项目使用 Rsbuild，环境变量通过 process.env 访问
 * 不需要 import.meta.env 类型定义
 */

declare namespace NodeJS {
  interface ProcessEnv {
    /** Mock 开关（使用 PUBLIC_ 前缀，Rsbuild 推荐） */
    readonly PUBLIC_MOCK_ENABLED?: string;
    /** Node 环境 */
    readonly NODE_ENV?: 'development' | 'production' | 'test';
  }
}
