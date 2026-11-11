package create

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"code.feizaonet.com/ai/harness/internal/harness/file"
	"code.feizaonet.com/ai/harness/internal/harness/tpl"
)

// Frontend template placeholders. During the port, nexus's Handlebars
// templates were converted to these non-conflicting __VAR__ placeholders so
// they do not collide with the literal "{{" that appears throughout JSX.
const (
	placeholderName        = "__NAME__"
	placeholderPascalName  = "__PASCAL_NAME__"
	placeholderTitleCase   = "__TITLE_CASE_NAME__"
	placeholderAbbreviate  = "__ABBREVIATE__"
	placeholderPort        = "__PORT__"
	placeholderDescription = "__DESCRIPTION__"
)

// microAppData holds the values used to render a micro sub-application template.
type microAppData struct {
	Name        string // kebab-case, e.g. "user-center"
	PascalName  string // "UserCenter"
	TitleCase   string // "User Center"
	Abbreviate  string // "UC"
	Port        int
	Description string
}

// placeholders returns the __VAR__ → value map for the micro app template.
func (d *microAppData) placeholders() map[string]string {
	return map[string]string{
		placeholderName:        d.Name,
		placeholderPascalName:  d.PascalName,
		placeholderTitleCase:   d.TitleCase,
		placeholderAbbreviate:  d.Abbreviate,
		placeholderPort:        fmt.Sprintf("%d", d.Port),
		placeholderDescription: d.Description,
	}
}

// consoleData holds the values used to render the dynamic files inside the
// console workspace (root package.json and apps/main/rsbuild.config.ts).
type consoleData struct {
	Name        string
	TitleCase   string
	Description string
}

func (d *consoleData) placeholders() map[string]string {
	return map[string]string{
		placeholderName:        d.Name,
		placeholderTitleCase:   d.TitleCase,
		placeholderDescription: d.Description,
	}
}

// renderFrontendDir walks every file under tplDir (a leading-"/" embedded path,
// e.g. "/console/micro"), replaces all __VAR__ placeholders, and writes the
// result under dstDir (an absolute filesystem path).
//
// Unlike helper.RenderTemplate, it does NOT use Go text/template: the source
// files contain literal "{{" (JSX object literals), which would conflict with
// Go's template delimiters. Plain string replacement is simpler and safer.
func renderFrontendDir(fm *file.FileManager, tplDir, dstDir string, repl map[string]string) error {
	return tpl.WalkDir(tplDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(tplDir, path)
		if err != nil {
			return fmt.Errorf("relative path for %q: %w", path, err)
		}

		content, err := tpl.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read template %q: %w", path, err)
		}

		out := replaceAll(string(content), repl)
		return fm.WriteFile(filepath.Join(dstDir, rel), []byte(out))
	})
}

// replaceAll applies every key→value replacement to s.
func replaceAll(s string, repl map[string]string) string {
	for k, v := range repl {
		s = strings.ReplaceAll(s, k, v)
	}
	return s
}

// toPascalCase converts "user-center" → "UserCenter".
func toPascalCase(name string) string {
	parts := strings.Split(name, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, "")
}

// toTitleCase converts "user-center" → "User Center".
func toTitleCase(name string) string {
	parts := strings.Split(name, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

// toAbbreviate converts "user-center" → "UC" (first letter of each hyphen
// segment, uppercased).
func toAbbreviate(name string) string {
	var sb strings.Builder
	for _, p := range strings.Split(name, "-") {
		if p == "" {
			continue
		}
		sb.WriteString(strings.ToUpper(p[:1]))
	}
	return sb.String()
}

// consoleDotfiles returns the hidden (dot-prefixed) files to generate for a
// console project. The asset generator skips dot-prefixed files, so these are embedded as
// Go string literals instead of being copied from the embedded filesystem.
func consoleDotfiles() map[string]string {
	return map[string]string{
		".npmrc": `# 通用 npm/pnpm 配置
# pnpm 特有配置已移至 .pnpmrc 文件，避免 npm 警告

# 严格检查 Node.js 和 pnpm 版本
engine-strict=true
`,
		".pnpmrc": `# pnpm 特有配置
# 这些配置只对 pnpm 有效，不会触发 npm 警告

# 将所有依赖提升到根 node_modules（类似 npm/yarn 的行为）
shamefully-hoist=true

# 不严格检查 peer dependencies
strict-peer-dependencies=false

# 自动安装 peer dependencies
auto-install-peers=true
`,
		".nvmrc":        "v24.13.0\n",
		".node-version": "24.13.0\n",
		".gitignore": `# Dependencies
node_modules
.pnpm-store

# Build outputs
dist
build
.next
out
storybook-static

# Turbo
.turbo

# IDE
.idea
*.swp
*.swo

# Environment
.env
.env.local
.env.*.local

# Logs
*.log
npm-debug.log*
pnpm-debug.log*
yarn-debug.log*
yarn-error.log*
lerna-debug.log*

# Test
coverage
.nyc_output

# Cache
.eslintcache
.stylelintcache
*.tsbuildinfo
.cache

# OS
.DS_Store
Thumbs.db
Desktop.ini

# Husky
.husky/_

# Storybook
storybook-static

# Generated API
packages/api-client/src/generated

# Source maps (optional, uncomment if not needed in repo)
# *.map

# Temporary files
*.tmp
*.temp
.tmp/
.temp/

# Lock file backups
*.lock.backup


*storybook.log
`,
		".prettierrc": `{
  "semi": true,
  "singleQuote": true,
  "tabWidth": 2,
  "trailingComma": "es5",
  "printWidth": 100,
  "bracketSpacing": true,
  "arrowParens": "avoid",
  "endOfLine": "lf",
  "jsxSingleQuote": false,
  "plugins": ["prettier-plugin-tailwindcss"]
}
`,
		".prettierignore": `# Prettier Ignore - 跳过不需要格式化的文件

# Dependencies
node_modules

# Build outputs
dist
build
.next
out
storybook-static

# Cache
.turbo
.eslintcache
.stylelintcache

# Lock files
pnpm-lock.yaml
package-lock.json
yarn.lock

# Minified files
*.min.js
*.min.css

# Source maps
*.map

# Generated files
packages/api-client/src/generated

# Coverage
coverage

# Temporary
*.tmp
*.temp
`,
		".stylelintignore": `# Stylelint Ignore - 跳过不需要检查的文件

# Dependencies
node_modules

# Build outputs
dist
build
.next
out
storybook-static

# Cache
.turbo

# Generated files
packages/api-client/src/generated

# Minified files
*.min.css

# Coverage
coverage
`,
		".cursorignore": `# Cursor AI Ignore - 提高索引效率
# 这些文件不会被 Cursor AI 助手索引

# Dependencies
node_modules/
.pnpm-store/

# Build outputs
dist/
build/
.next/
out/
storybook-static/

# Turbo cache
.turbo/

# Lock files
pnpm-lock.yaml
package-lock.json
yarn.lock

# Generated files
packages/api-client/src/generated/

# Compiled/minified
*.min.js
*.min.css
*.map
*.tsbuildinfo

# Cache
.eslintcache
.stylelintcache

# Test coverage
coverage/
.nyc_output/

# IDE
.idea/

# OS
.DS_Store
Thumbs.db

# Logs
*.log
npm-debug.log*
pnpm-debug.log*

# Environment (安全考虑)
.env
.env.local
.env.*.local
`,
		".cursorrules": `# 前端工程规范

本工程是基于 pnpm + Turborepo 的前端微前端 Monorepo（React 19 + Rsbuild + Wujie + AntD 6）。
完整规范见 ` + "`harness convention web-frontend`" + `。

## 环境要求（强制）
- Node.js v24.13.0、pnpm v10.x，通过 scripts/check-env.js 在 preinstall 校验。
- 执行任何终端命令前先 ` + "`nvm use 24`" + `。

## 技术栈
React 19 · Rsbuild · Wujie · Zustand · React Router 7 · AntD 6 · Tailwind CSS v4 + SCSS Modules · MSW

## 目录结构
- apps/：main（微前端基座）+ 各子应用
- packages/：app-config / ui / auth / mock / utils / sub-app-runtime / api-client

## 命名规范（强制）
- 组件/页面 PascalCase、工具函数 camelCase、样式 styles.module.scss、Hook use 前缀、常量 UPPER_CASE。

## 组件规范（建议）
- FC<Props> + 具名导出 + 默认导出；props 用 interface + JSDoc。

## Zustand Store 规范
- create<T>()(persist(...))，storage 用 createJSONStorage(() => localStorage)。

## 样式规范
- 优先 Tailwind 原子类，复杂样式用 SCSS Modules，clsx 合并类名。

## 路由规范（强制）
- 页面 lazy(() => import(...)) 懒加载；子应用路由在 src/routes/config.ts 的 routeConfig 配置。

## 微前端（Wujie）（强制）
- 子应用入口 createSubApp(config)，业务只改 app.config.tsx。
- 主应用在 apps/main/src/hooks/useSubAppConfig.ts 注册子应用。
- 主子通信：bus.$emit / window.$wujie?.bus.$on。

## Git 提交规范（强制）
- Conventional Commits，用 pnpm commit。
`,
	}
}
