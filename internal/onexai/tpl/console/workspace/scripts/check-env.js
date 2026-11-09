#!/usr/bin/env node

/**
 * 环境检查脚本
 * 检查 Node.js 和 pnpm 版本是否满足要求
 */

import { execSync } from 'child_process';

const REQUIRED_NODE_VERSION = '24.13.0';
const REQUIRED_PNPM_VERSION = '10.28.1';

function getVersion(command) {
  try {
    return execSync(command, { encoding: 'utf-8' }).trim().replace(/^v/, '');
  } catch {
    return null;
  }
}

function compareVersions(current, required) {
  const currentParts = current.split('.').map(Number);
  const requiredParts = required.split('.').map(Number);

  for (let i = 0; i < 3; i++) {
    const curr = currentParts[i] || 0;
    const req = requiredParts[i] || 0;
    if (curr < req) return -1;
    if (curr > req) return 1;
  }
  return 0;
}

function checkVersion(name, command, required, minOnly = false) {
  const current = getVersion(command);

  if (!current) {
    console.error(`\x1b[31m✖ ${name} 未安装\x1b[0m`);
    console.error(`  请安装 ${name} ${required} 或更高版本`);
    return false;
  }

  const comparison = compareVersions(current, required);

  if (minOnly) {
    // 只检查最低版本
    if (comparison < 0) {
      console.error(`\x1b[31m✖ ${name} 版本过低\x1b[0m`);
      console.error(`  当前版本: ${current}`);
      console.error(`  最低要求: ${required}`);
      return false;
    }
    console.log(`\x1b[32m✔ ${name}: ${current} (>= ${required})\x1b[0m`);
  } else {
    // 检查精确版本
    if (comparison !== 0) {
      console.error(`\x1b[33m⚠ ${name} 版本不匹配\x1b[0m`);
      console.error(`  当前版本: ${current}`);
      console.error(`  推荐版本: ${required}`);
      // 版本不匹配时只警告，不阻止
      return true;
    }
    console.log(`\x1b[32m✔ ${name}: ${current}\x1b[0m`);
  }

  return true;
}

console.log('\n🔍 检查开发环境...\n');

const nodeOk = checkVersion('Node.js', 'node -v', REQUIRED_NODE_VERSION);
const pnpmOk = checkVersion('pnpm', 'pnpm -v', REQUIRED_PNPM_VERSION);

console.log('');

if (!nodeOk || !pnpmOk) {
  console.error('\x1b[31m环境检查失败，请安装正确版本的依赖：\x1b[0m');
  console.error(`  Node.js: ${REQUIRED_NODE_VERSION}`);
  console.error(`  pnpm: ${REQUIRED_PNPM_VERSION}`);
  console.error('\n推荐使用以下命令安装：');
  console.error('  nvm install 24.13.0');
  console.error('  npm install -g pnpm@10.28.1');
  console.error('');
  process.exit(1);
}

console.log('\x1b[32m✔ 环境检查通过\x1b[0m\n');
