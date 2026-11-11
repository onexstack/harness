---
use: rest-api
title: REST API Conventions
short: 'Get REST API design conventions: URI naming, HTTP methods, versioning, error responses, and pagination'
group: API & Error Handling
---



The specification documents have been processed into AI-friendly content

# REST API Conventions (REST API 设计规范)

> **Level**: Mandatory | **Scope**: All REST APIs

本规范覆盖 REST API 设计的五个核心维度：URI 命名、HTTP 方法语义、版本化、分页与错误返回。错误返回的完整细则见 `harness convention error-return`，本规范仅保留摘要与交叉引用，避免重复。

---

## 1. URI Naming (URI 命名)

### 强制规则

| # | Rule | Correct | Wrong |
|---|---|---|---|
| 1 | 用名词复数表示资源集合 | `/users`, `/posts` | `/user`, `/getUsers` |
| 2 | 层级关系用路径表达 | `/users/{id}/posts` | `/getPostsByUser` |
| 3 | 多词资源用连字符 `-` | `/blog-posts` | `/blog_posts`, `/blogPosts` |
| 4 | 全小写 | `/users` | `/Users`, `/USERS` |
| 5 | 不在 URI 中用动词 | `/posts`（POST 方法表达创建） | `/createPost` |
| 6 | 不用尾斜杠 | `/users` | `/users/` |
| 7 | 过滤/排序/分页用查询参数 | `/posts?status=draft&sort=created_at&page=2` | `/posts/draft/page2` |
| 8 | 单个资源用 `/{id}` | `/users/{userID}` | `/users?id=123` |

### 示例

```
GET    /users                    # 用户列表
GET    /users/{id}               # 单个用户
POST   /users                    # 创建用户
PUT    /users/{id}               # 全量更新用户
PATCH  /users/{id}               # 部分更新用户
DELETE /users/{id}               # 删除用户
GET    /users/{id}/posts         # 用户的文章（子资源）
```

---

## 2. HTTP Methods (HTTP 方法语义)

| Method | 语义 | 幂等 | 安全 |
|---|---|---|---|
| `GET` | 读取资源 | 是 | 是 |
| `POST` | 创建资源 | 否 | 否 |
| `PUT` | 全量替换资源 | 是 | 否 |
| `PATCH` | 部分更新资源 | 否 | 否 |
| `DELETE` | 删除资源 | 是 | 否 |

- **幂等**：重复调用产生相同结果（GET/PUT/DELETE 幂等，POST 非幂等）。
- **安全**：不改变服务端状态（仅 GET/HEAD）。
- **创建**用 `POST`；**全量替换**用 `PUT`；**部分更新**用 `PATCH`。

### 状态码约定

| 场景 | 状态码 |
|---|---|
| 创建成功 | `201 Created` |
| 删除成功（无返回体） | `204 No Content` |
| 读取/更新成功 | `200 OK` |
| 异步任务已接受 | `202 Accepted` |
| 参数错误 | `400 Bad Request` |
| 未认证 | `401 Unauthorized` |
| 无权限 | `403 Forbidden` |
| 资源不存在 | `404 Not Found` |
| 冲突（如重复创建） | `409 Conflict` |

---

## 3. API Versioning (版本化)

采用 URL path 版本化，主版本号置于路径首段：

```
GET /v1/users
GET /v1/users/{id}
```

- 破坏性变更必须提升主版本号（`/v1` → `/v2`），旧版本保留过渡期后下线。
- 向后兼容的新字段/新端点不提升主版本号。
- 版本号用整数（`v1`、`v2`），不用日期（`v2024-01`）。

---

## 4. Pagination (分页)

列表接口必须支持分页，用查询参数：

```
GET /users?page=2&pageSize=20
```

| 参数 | 含义 | 默认值 |
|---|---|---|
| `page` | 页码（从 1 开始） | 1 |
| `pageSize` | 每页条数 | 20（上限 100） |

响应结构（扁平对象，非数组包裹）：

```json
{
  "data": [ ... ],
  "total": 137,
  "page": 2,
  "pageSize": 20
}
```

- `total` 可选（大表可省略，避免 COUNT 开销）。
- 分页/排序/过滤统一用查询参数，不进路径。

---

## 5. Idempotency (幂等性)

- `PUT`/`DELETE` 天然幂等，可安全重试。
- `POST`（创建）非幂等，客户端需幂等时用 `Idempotency-Key` 请求头：

```
POST /users
Idempotency-Key: 7f3a1c2e-...
```

服务端用该键去重，同一键重复请求返回首次结果，避免重复创建。

---

## 6. Error Responses (错误返回)

错误返回遵循以下核心规则（完整细则见 `harness convention error-return`）：

| Rule | Requirement |
|------|-------------|
| HTTP 状态码 | 返回真实状态码（200/400/404/500），禁止「恒 200」 |
| 错误类型 | 所有错误值为 `*errorsx.ErrorX`（来自 `onexstack/onexstack/pkg/errorsx`） |
| 错误码格式 | `PlatformError.SpecificError`（如 `NotFound.UserNotFound`） |
| 响应体 | 扁平对象 `{ "code": "...", "message": "..." }`，禁止错误数组 |
| 错误源点 | 源点用 `errno.ErrXXX` 封装一次，上层可 `%w` 补上下文，不重复赋码 |
| 安全 | `message` 不得含敏感信息（ID、IP、用户名、内部路径、堆栈、SQL） |

### 错误响应示例

```json
HTTP/1.1 404 Not Found
{
  "code": "NotFound.UserNotFound",
  "message": "User not found."
}
```

平台级错误码表与实现细节见 `harness convention error-return`。
