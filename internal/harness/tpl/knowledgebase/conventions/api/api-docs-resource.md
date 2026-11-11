---
use: api-docs-resource
title: API Resource Documentation Template (单资源 API 文档模板)
short: 'Template for documenting a single REST resource: 5-section per-endpoint format, parameter tables, curl examples, and resource-specific struct definitions'
group: API & Error Handling
---

# API Resource Documentation Template

> **Level**: Mandatory | **Scope**: All REST resource documentation files
>
> For the full documentation set (README, CHANGELOG, generic, struct, multiple resources), see `harness convention api-docs`.

This template covers **one resource doc file** (e.g., `user.md`, `secret.md`). Use it when documenting a single REST resource or adding new endpoints to an existing resource file.

---

## Output Language Requirement

**All generated API documentation MUST be written in Chinese (Simplified).** This includes:
- Section headings, table column headers, and static labels (use the Chinese text in the templates below verbatim)
- Endpoint descriptions, parameter descriptions, and struct descriptions
- curl example annotations

Technical identifiers (parameter names, type names, HTTP methods, paths, JSON keys) stay in their original form (English/camelCase).

---

## File Naming

One file per REST resource, named after the resource (singular, lowercase):

```
docs/guide/zh-CN/api/
  user.md      ← User resource
  secret.md    ← Secret resource
  policy.md    ← Policy resource
```

---

## File Structure

```markdown
# {{resource name in Chinese}}相关接口

## 1. {{endpoint 1 name in Chinese}}
## 2. {{endpoint 2 name in Chinese}}
...
## N. {{endpoint N name in Chinese}}

## 数据结构

### {{StructName1}}
### {{StructName2}}
```

**Data Structures**: Only include structs **actually referenced** in this resource file's endpoints. Do not copy all structs from a global struct.md.

---

## Per-Endpoint Template (5-Section Format)

Each endpoint follows exactly this 5-section structure. Copy the block below for each endpoint and fill in the `{{}}` placeholders.

Instructions:
- Include only the parameter-type subsections (`**Header 参数**`, `**Path 参数**`, etc.) that actually apply; omit any that have no parameters.
- Write `Null` (capital N) for output when the endpoint returns no body.
- The `{{}}` hints are replaced by Chinese text in the final document.

````markdown
## {{N}}. {{endpoint name in Chinese}}

### 接口描述

{{one sentence in Chinese describing what the endpoint does, ending with a Chinese period "。"}}

### 请求方法

{{HTTP_METHOD}} {{/vN/resource/path}}

### 输入参数

**Header 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| {{name}} | {{是/否}} | String | {{description in Chinese}} |

**Path 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| {{name}} | 是 | String | {{resource name description in Chinese, e.g., 资源名称（用户名）}} |

**Query 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| {{name}} | {{是/否}} | {{type}} | {{description in Chinese}} |

**Body 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| {{name}} | {{是/否}} | {{String/Int64/Boolean/[StructName](./struct.md#StructName)}} | {{description in Chinese}} |

### 输出参数

| 参数名称 | 类型 | 描述 |
| -------- | ---- | ---- |
| {{name}} | {{type}} | {{description in Chinese}} |

### 请求示例

**输入示例**

```bash
curl -X{{METHOD}} -H'Content-Type: application/json' \
  -H'Authorization: Bearer $Token' \
  -d'{{request body JSON, omit this flag if no body}}' \
  http://{{host}}/{{vN/resource/path}}
```

**输出示例**

```json
{{response JSON example; write null if no response body}}
```
````

---

## Parameter Types

| Go / Proto Type | Doc Type |
|-----------------|----------|
| `string` | `String` |
| `int32`, `int64` | `Int32`, `Int64` |
| `uint32`, `uint64` | `Uint32`, `Uint64` |
| `bool` | `Boolean` |
| `repeated string` | `Array of String` |
| message / struct | `[TypeName](./struct.md#TypeName)` or `[TypeName](#TypeName)` (same file) |
| empty / void | `Null` |

---

## Data Structures Section

At the end of the file, document only the structs **used in this resource's endpoints**. Use this template for each struct:

````markdown
## 数据结构

### {{StructName}}

{{one sentence in Chinese describing the struct's purpose and usage}}

| 参数名称 | 类型 | 必选 | 描述 |
| -------- | ---- | ---- | ---- |
| {{field}} | {{type}} | {{是/否}} | {{description in Chinese; note if output-only: 输出参数，无需传入}} |
````

---

## Complete Example: User Resource

The following shows a complete `user.md` with two representative endpoints (Create and List) and their referenced structs.

````markdown
# 用户相关接口

## 1. 创建用户

### 接口描述

创建用户。

### 请求方法

POST /v1/users

### 输入参数

**Body 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| metadata | 是 | [ObjectMeta](#ObjectMeta) | REST 资源的元数据 |
| nickname | 是 | String | 昵称 |
| password | 是 | String | 密码 |
| email    | 是 | String | 邮箱地址 |
| phone    | 否 | String | 电话号码 |

### 输出参数

| 参数名称 | 类型 | 描述 |
| -------- | ---- | ---- |
| metadata | [ObjectMeta](#ObjectMeta) | REST 资源的元数据 |
| nickname | String | 昵称 |
| email    | String | 邮箱地址 |
| phone    | String | 电话号码 |

### 请求示例

**输入示例**

```bash
curl -XPOST -H'Content-Type: application/json' \
  -H'Authorization: Bearer $Token' \
  -d'{"metadata":{"name":"foo"},"nickname":"foo","password":"Foo@2020","email":"foo@example.com"}' \
  http://onex.example.com:8080/v1/users
```

**输出示例**

```json
{
  "metadata": {
    "name": "foo",
    "id": 31,
    "createdAt": "2024-01-01T00:00:00+08:00",
    "updatedAt": "2024-01-01T00:00:00+08:00"
  },
  "nickname": "foo",
  "email": "foo@example.com",
  "phone": ""
}
```

## 2. 查询用户列表

### 接口描述

查询用户列表。

### 请求方法

GET /v1/users

### 输入参数

**Query 参数**

| 参数名称 | 必选 | 类型 | 描述 |
| -------- | ---- | ---- | ---- |
| offset | 否 | Int64 | 偏移量，默认 0 |
| limit  | 否 | Int64 | 返回数量，默认 20，最大 100 |

### 输出参数

| 参数名称   | 类型 | 描述 |
| ---------- | ---- | ---- |
| totalCount | Int64 | 用户总数 |
| items | Array of [User](#User) | 用户列表 |

### 请求示例

**输入示例**

```bash
curl -XGET -H'Authorization: Bearer $Token' \
  'http://onex.example.com:8080/v1/users?offset=0&limit=10'
```

**输出示例**

```json
{
  "totalCount": 1,
  "items": [
    {
      "metadata": {"name": "foo", "id": 31, "createdAt": "2024-01-01T00:00:00+08:00", "updatedAt": "2024-01-01T00:00:00+08:00"},
      "nickname": "foo",
      "email": "foo@example.com",
      "phone": ""
    }
  ]
}
```

## 数据结构

### ObjectMeta

REST 资源的元数据，所有资源均包含此结构。`name` 为输入参数，其余为输出参数。

| 参数名称  | 类型   | 必选 | 描述 |
| --------- | ------ | ---- | ---- |
| name      | String | 是   | 资源名称（创建时传入，全局唯一） |
| id        | Uint64 | 否   | 资源 ID（服务端自动生成，输出参数，无需传入） |
| createdAt | String | 否   | 创建时间，RFC3339 格式（输出参数，无需传入） |
| updatedAt | String | 否   | 最后更新时间，RFC3339 格式（输出参数，无需传入） |

### User

用户信息。

| 参数名称 | 类型 | 描述 |
| -------- | ---- | ---- |
| metadata | [ObjectMeta](#ObjectMeta) | REST 资源的元数据 |
| nickname | String | 昵称 |
| email    | String | 邮箱地址 |
| phone    | String | 电话号码 |
````

---

## Checklist

Before considering a resource doc complete:

- [ ] All generated text is written in Chinese (descriptions, struct comments, parameter descriptions)
- [ ] Every endpoint has all 5 sections (接口描述 / 请求方法 / 输入参数 / 输出参数 / 请求示例)
- [ ] Input section omits parameter-type blocks that don't apply (no empty tables)
- [ ] Output says `Null` when the endpoint returns no body
- [ ] curl examples use realistic but non-sensitive values
- [ ] Data structures section only contains structs referenced in this file
- [ ] Struct cross-references use `[TypeName](#TypeName)` (same-file) or `[TypeName](./struct.md#TypeName)` (cross-file)
