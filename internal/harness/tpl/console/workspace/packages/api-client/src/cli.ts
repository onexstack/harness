/**
 * API SDK 生成工具 CLI
 *
 * 与 @nexus/sub-app-runtime 深度集成的 API 代码生成器
 * API 配置合并在 app.config.tsx 中
 *
 * 使用方式:
 *   nexus-api generate                                    # 从 app.config 读取 openapi 源
 *   nexus-api generate --input ./openapi.json             # 从 CLI 参数指定
 *
 * 配置优先级:
 *   1. CLI --input 参数（最高优先级）
 *   2. app.config.tsx 中的 api.openapi 字段
 *   3. package.json 中的 nexus.api.openapi 字段
 */

import { execSync } from 'node:child_process';
import { existsSync, mkdirSync, rmSync, writeFileSync, readFileSync } from 'node:fs';
import { resolve, relative, isAbsolute, basename } from 'node:path';

interface CliArgs {
  command: string | null;
  input: string | null;
  output: string;
  clean: boolean;
  help: boolean;
}

interface PackageJson {
  name?: string;
  dependencies?: Record<string, string>;
  devDependencies?: Record<string, string>;
  nexus?: {
    api?: {
      openapi?: string;
    };
  };
}

// 颜色输出辅助函数
const colors = {
  cyan: (text: string) => `\x1b[36m${text}\x1b[0m`,
  green: (text: string) => `\x1b[32m${text}\x1b[0m`,
  yellow: (text: string) => `\x1b[33m${text}\x1b[0m`,
  red: (text: string) => `\x1b[31m${text}\x1b[0m`,
  dim: (text: string) => `\x1b[2m${text}\x1b[0m`,
  bold: (text: string) => `\x1b[1m${text}\x1b[0m`,
};

// 解析命令行参数
function parseArgs(args: string[]): CliArgs {
  const result: CliArgs = {
    command: null,
    input: null,
    output: 'api',
    clean: true,
    help: false,
  };

  for (let i = 0; i < args.length; i++) {
    const arg = args[i] ?? '';
    const nextArg = args[i + 1];

    // 第一个非 flag 参数作为命令
    if (!arg.startsWith('-') && !result.command) {
      result.command = arg;
      continue;
    }

    switch (arg) {
      case '--input':
      case '-i':
        result.input = nextArg ?? null;
        i++;
        break;
      case '--output':
      case '-o':
        result.output = nextArg ?? 'api';
        i++;
        break;
      case '--clean':
      case '-c':
        result.clean = true;
        break;
      case '--no-clean':
        result.clean = false;
        break;
      case '--help':
      case '-h':
        result.help = true;
        break;
    }
  }

  return result;
}

// 显示帮助信息
function showHelp(): void {
  console.log(`
${colors.cyan('API SDK 生成工具')} ${colors.dim('- 与 @nexus/sub-app-runtime 深度集成')}

${colors.yellow('命令:')}
  generate, gen    生成 API 代码

${colors.yellow('使用方式:')}
  nexus-api generate                              # 从 app.config 读取 openapi 源
  nexus-api generate --input <openapi-json>       # 从 CLI 参数指定

${colors.yellow('参数:')}
  --input, -i    OpenAPI JSON 文件路径或 URL ${colors.dim('(可选)')}
                 支持本地文件: ./openapi.json, /path/to/openapi.json
                 支持远程 URL: https://api.example.com/openapi.json
                 
                 ${colors.bold('配置优先级:')}
                 1. CLI --input 参数（最高优先级）
                 2. app.config.tsx 中的 api.openapi 字段
                 3. package.json 中的 nexus.api.openapi 字段
  
  --output, -o   输出目录名称 ${colors.dim('(默认: api)')}
                 生成的代码将放在 src/<output>/
  
  --clean, -c    生成前清理 generated 目录 ${colors.dim('(默认: true)')}
  --no-clean     不清理目录

  --help, -h     显示帮助信息

${colors.yellow('配置方式:')}
  ${colors.bold('在 app.config.tsx 中添加 api 配置:')}
  
  export default defineConfig({
    name: 'my-app',
    routes: [...],
    auth: {...},
    
    // API 配置
    api: {
      openapi: 'https://api.example.com/openapi.json',
      baseURL: '/api',
      timeout: 30000,
    },
  });

${colors.yellow('示例:')}
  # 从 app.config.tsx 读取配置
  nexus-api generate

  # 临时使用其他 OpenAPI 源
  nexus-api generate --input ./local-openapi.json

${colors.yellow('生成结构:')}
  src/api/
  ├── index.ts              # 导出入口
  └── generated/            # 自动生成目录
      ├── client.gen.ts     # hey-api 客户端
      ├── sdk.gen.ts        # API 函数
      └── types.gen.ts      # 类型定义

${colors.yellow('使用方式:')}
  // 直接导入使用，Token/401 自动从 app.config 处理
  import { getApiV1Users, postApiV1Login } from '@/api';
  
  const { data } = await getApiV1Users({ query: { page: 1 } });
`);
}

// 判断是否是 URL
function isURL(str: string): boolean {
  return str.startsWith('http://') || str.startsWith('https://');
}

// 读取 package.json
function readPackageJson(cwd: string): PackageJson | null {
  const pkgPath = resolve(cwd, 'package.json');
  if (!existsSync(pkgPath)) {
    return null;
  }
  try {
    return JSON.parse(readFileSync(pkgPath, 'utf-8'));
  } catch {
    return null;
  }
}

// 从 app.config.tsx 读取 openapi 配置
function readAppConfigOpenapi(cwd: string): string | null {
  // 尝试 .tsx 和 .ts 扩展名
  const extensions = ['.tsx', '.ts'];

  for (const ext of extensions) {
    const appConfigPath = resolve(cwd, 'src', `app.config${ext}`);
    if (!existsSync(appConfigPath)) {
      continue;
    }

    try {
      const content = readFileSync(appConfigPath, 'utf-8');
      // 匹配 api: { ... openapi: '...' ... } 中的 openapi 字段
      // 支持多行匹配
      const apiBlockMatch = content.match(
        /api:\s*\{[\s\S]*?openapi:\s*['"`]([^'"`]+)['"`][\s\S]*?\}/
      );
      if (apiBlockMatch && apiBlockMatch[1]) {
        return apiBlockMatch[1];
      }
    } catch {
      // 忽略读取错误
    }
  }
  return null;
}

// 获取 OpenAPI 源（按优先级）
function getOpenapiSource(cwd: string, args: CliArgs): string | null {
  // 优先级 1: CLI 参数
  if (args.input) {
    console.log(`  ${colors.dim('配置来源:')} CLI --input 参数`);
    return args.input;
  }

  // 优先级 2: app.config.tsx 中的 api.openapi
  const appConfigOpenapi = readAppConfigOpenapi(cwd);
  if (appConfigOpenapi) {
    console.log(`  ${colors.dim('配置来源:')} src/app.config.tsx api.openapi`);
    return appConfigOpenapi;
  }

  // 优先级 3: package.json
  const pkg = readPackageJson(cwd);
  if (pkg?.nexus?.api?.openapi) {
    console.log(`  ${colors.dim('配置来源:')} package.json nexus.api.openapi`);
    return pkg.nexus.api.openapi;
  }

  return null;
}

// 清理目录
function cleanDirectory(dir: string): void {
  if (existsSync(dir)) {
    console.log(`  ${colors.yellow('→')} 清理目录: ${basename(dir)}/`);
    rmSync(dir, { recursive: true, force: true });
  }
}

// 创建 API 目录结构
function createApiStructure(
  cwd: string,
  outputDir: string
): { apiDir: string; generatedDir: string } {
  const apiDir = resolve(cwd, 'src', outputDir);
  const generatedDir = resolve(apiDir, 'generated');

  if (!existsSync(apiDir)) {
    mkdirSync(apiDir, { recursive: true });
  }
  if (!existsSync(generatedDir)) {
    mkdirSync(generatedDir, { recursive: true });
  }

  return { apiDir, generatedDir };
}

// 创建入口文件
function createIndexFile(apiDir: string, outputDir: string): void {
  const indexPath = resolve(apiDir, 'index.ts');

  // 如果文件已存在，不覆盖
  if (existsSync(indexPath)) {
    console.log(`  ${colors.dim('○')} 入口文件已存在: ${outputDir}/index.ts`);
    return;
  }

  const indexContent = `/**
 * API 模块入口
 *
 * 首次生成后可自定义，重新生成时不会覆盖
 * API 配置在 app.config.tsx 的 api 字段中
 */

// 自动生成的 API SDK 和类型
export * from './generated';
`;

  writeFileSync(indexPath, indexContent);
  console.log(`  ${colors.green('✔')} 创建入口文件: ${outputDir}/index.ts`);
}

// 创建 openapi-ts 配置文件（使用内置的 @hey-api/client-axios 插件）
function createOpenapiConfig(cwd: string, inputPath: string, outputDir: string): string {
  const configPath = resolve(cwd, 'openapi-ts.config.ts');

  // 计算输入文件的相对路径
  let inputForConfig = inputPath;
  if (!isURL(inputPath) && isAbsolute(inputPath)) {
    inputForConfig = relative(cwd, inputPath);
    // 如果相对路径不以 . 或 / 开头，添加 ./
    if (!inputForConfig.startsWith('.') && !inputForConfig.startsWith('/')) {
      inputForConfig = './' + inputForConfig;
    }
  }

  const configContent = `import { defineConfig } from '@hey-api/openapi-ts';

export default defineConfig({
  input: '${inputForConfig}',
  output: {
    path: './src/${outputDir}/generated',
    format: 'prettier',
    lint: 'eslint',
  },
  plugins: [
    {
      name: '@hey-api/typescript',
      enums: 'javascript',
    },
    {
      name: '@hey-api/client-axios',
    },
    '@hey-api/sdk',
  ],
});
`;

  writeFileSync(configPath, configContent);
  console.log(`  ${colors.green('✔')} 创建临时配置: openapi-ts.config.ts`);

  return configPath;
}

// 检查依赖是否安装
function checkDependencies(cwd: string): { hasDev: boolean; hasProd: boolean } {
  const pkg = readPackageJson(cwd);
  if (!pkg) {
    console.error(colors.red('错误: 当前目录不是有效的 npm 项目（找不到 package.json）'));
    process.exit(1);
  }

  const hasDev = pkg.devDependencies?.['@hey-api/openapi-ts'] !== undefined;
  const hasProd = pkg.dependencies?.['axios'] !== undefined;

  return { hasDev, hasProd };
}

// 运行代码生成
function runCodeGeneration(cwd: string, configPath: string): boolean {
  console.log(`\n${colors.cyan('正在生成 API 代码...')}\n`);

  try {
    execSync('npx openapi-ts', {
      cwd,
      stdio: 'inherit',
    });
    console.log(`\n${colors.green('✔ API 代码生成成功')}`);
    return true;
  } catch {
    console.error(`\n${colors.red('✖ API 代码生成失败')}`);
    console.error('请确保已安装依赖: pnpm install');
    return false;
  } finally {
    // 删除临时配置文件
    if (existsSync(configPath)) {
      rmSync(configPath);
      console.log(`  ${colors.dim('○')} 清理临时配置: openapi-ts.config.ts`);
    }
  }
}

// 配置客户端拦截器（修改 client.gen.ts）
function configureClientInterceptors(apiDir: string, outputDir: string): void {
  const generatedDir = resolve(apiDir, 'generated');
  if (!existsSync(generatedDir)) {
    return;
  }

  // 检查是否存在 client.gen.ts（hey-api 生成的）
  const clientGenPath = resolve(generatedDir, 'client.gen.ts');
  if (!existsSync(clientGenPath)) {
    console.log(`  ${colors.yellow('⚠')} 未找到 client.gen.ts，跳过拦截器配置`);
    return;
  }

  // 读取并修改 client.gen.ts，注入我们的拦截器
  let clientContent = readFileSync(clientGenPath, 'utf-8');

  // 检查是否已经注入过
  if (clientContent.includes('createApiClientFromAppConfig')) {
    console.log(`  ${colors.dim('○')} 客户端已配置拦截器`);
    return;
  }

  // 在文件开头添加导入
  const importStatement = `import { createApiClientFromAppConfig } from '@nexus/api-client';
import appConfig from '../../app.config';

`;

  // 查找 export const client = createClient 的位置
  const clientPattern = /export const client = createClient\(/;
  if (clientPattern.test(clientContent)) {
    // 在文件末尾添加拦截器设置
    const interceptorSetup = `

// 从 app.config 创建 API 客户端并设置拦截器
const apiClient = createApiClientFromAppConfig(appConfig);

// 将配置应用到 hey-api 生成的 client
client.setConfig({
  baseURL: appConfig.api?.baseURL,
  timeout: appConfig.api?.timeout,
  headers: {
    'X-App-Name': appConfig.name,
    ...appConfig.api?.headers,
  },
});

// 复制拦截器到 client.instance
// 注意：hey-api 的 client 和我们的 apiClient 共享相同的配置
apiClient.instance.interceptors.request.handlers.forEach(handler => {
  client.instance.interceptors.request.use(handler.fulfilled, handler.rejected);
});
apiClient.instance.interceptors.response.handlers.forEach(handler => {
  client.instance.interceptors.response.use(handler.fulfilled, handler.rejected);
});
`;
    clientContent = importStatement + clientContent + interceptorSetup;
    writeFileSync(clientGenPath, clientContent);
    console.log(`  ${colors.green('✔')} 配置客户端拦截器: ${outputDir}/generated/client.gen.ts`);
  } else {
    console.log(`  ${colors.yellow('⚠')} 未找到 client 导出，跳过拦截器配置`);
  }
}

// generate 命令处理
async function handleGenerate(args: CliArgs): Promise<void> {
  const cwd = process.cwd();

  console.log(`\n${colors.cyan('🔧 API SDK 生成工具')} ${colors.dim('v2.0')}\n`);

  // 获取 OpenAPI 源
  const openapiSource = getOpenapiSource(cwd, args);

  if (!openapiSource) {
    console.error(colors.red('\n错误: 未找到 OpenAPI 源'));
    console.error(`
请通过以下方式之一指定 OpenAPI 文档：

1. CLI 参数:
   ${colors.cyan('nexus-api generate --input ./openapi.json')}

2. app.config.tsx:
   ${colors.dim('在 api 配置块中设置 openapi 字段')}
   api: {
     openapi: 'https://api.example.com/openapi.json',
     baseURL: '/api',
   }

3. package.json:
   ${colors.dim('{ "nexus": { "api": { "openapi": "./openapi.json" } } }')}
`);
    process.exit(1);
  }

  console.log(`  ${colors.bold('OpenAPI 源:')} ${openapiSource}`);
  console.log(`  ${colors.bold('输出目录:')} src/${args.output}/`);
  console.log('');

  // 处理输入路径
  let inputPath = openapiSource;
  if (!isURL(inputPath)) {
    // 相对路径转为绝对路径
    if (!isAbsolute(inputPath)) {
      inputPath = resolve(cwd, inputPath);
    }

    // 检查文件是否存在
    if (!existsSync(inputPath)) {
      console.error(colors.red(`错误: 文件不存在: ${inputPath}`));
      process.exit(1);
    }
  }

  // 检查依赖
  const { hasDev, hasProd } = checkDependencies(cwd);
  const missingDeps: string[] = [];
  if (!hasDev) missingDeps.push('@hey-api/openapi-ts (dev)');
  if (!hasProd) missingDeps.push('axios');

  if (missingDeps.length > 0) {
    console.log(colors.yellow('⚠ 缺少依赖:'));
    missingDeps.forEach(dep => console.log(`  - ${dep}`));
    console.log('');
    console.log('请先安装:');
    if (!hasDev) {
      console.log(`  ${colors.cyan('pnpm add -D @hey-api/openapi-ts')}`);
    }
    if (!hasProd) {
      console.log(`  ${colors.cyan('pnpm add axios')}`);
    }
    console.log('');
  }

  // 清理 generated 目录
  if (args.clean) {
    const generatedDir = resolve(cwd, 'src', args.output, 'generated');
    cleanDirectory(generatedDir);
  }

  console.log(colors.yellow('创建目录结构...'));

  // 创建目录结构
  const { apiDir } = createApiStructure(cwd, args.output);

  // 创建入口文件（首次生成）
  createIndexFile(apiDir, args.output);

  // 创建 openapi-ts 配置
  const configPath = createOpenapiConfig(cwd, inputPath, args.output);

  // 运行代码生成
  const success = runCodeGeneration(cwd, configPath);

  if (success) {
    // 配置客户端拦截器
    console.log(colors.yellow('\n配置客户端...'));
    configureClientInterceptors(apiDir, args.output);

    console.log(`\n${colors.green('✔ 完成！')}`);
    console.log(`
${colors.yellow('使用方式:')}

${colors.dim('// 直接导入使用，Token/401 自动从 app.config 处理')}
import { getApiV1Users, postApiV1Login } from '@/${args.output}';

${colors.dim('// 调用 API')}
const { data } = await getApiV1Users({
  query: { page: 1, pageSize: 10 }
});

${colors.yellow('配置说明:')}
${colors.dim('# API 配置在 app.config.tsx 的 api 字段中')}
${colors.dim('# Token 和 401 处理自动从 auth 配置推断')}
`);
  }
}

// 主函数
async function main(): Promise<void> {
  const args = parseArgs(process.argv.slice(2));

  if (args.help) {
    showHelp();
    process.exit(0);
  }

  if (!args.command) {
    // 默认执行 generate
    args.command = 'generate';
  }

  switch (args.command) {
    case 'generate':
    case 'gen':
      await handleGenerate(args);
      break;
    default:
      console.error(colors.red(`未知命令: ${args.command}`));
      showHelp();
      process.exit(1);
  }
}

main().catch(error => {
  console.error(colors.red('执行出错:'), error);
  process.exit(1);
});
