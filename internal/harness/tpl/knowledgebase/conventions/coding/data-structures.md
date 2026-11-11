---
use: data-structures
title: Data Structures Conventions
short: 'Get data structures conventions: slice/map preallocation, container/heap/list/ring, strings.Builder vs bytes.Buffer, generic collections, pointer types, copy semantics'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Go Data Structures Conventions (数据结构规范)

内置与标准库数据结构：内部原理、正确用法与选择指导。

## Best Practices Summary (最佳实践)

| # | Rule | Details |
|---|---|---|
| 1 | 已知大小预分配切片/map | `make(T, 0, n)` / `make(map[K]V, n)` 避免重复增长拷贝与 rehash |
| 2 | 数组仅用于固定编译期大小 | 哈希摘要、IPv4 地址、矩阵维度 |
| 3 | 不依赖切片容量增长时机 | 增长算法随 Go 版本变化，代码不应依赖何时分配新 backing array |
| 4 | `container/heap` 做优先队列 | `container/list` 仅频繁中间插入时用，`container/ring` 做定长环形缓冲 |
| 5 | `strings.Builder` 拼接字符串 | `bytes.Buffer` 用于双向 I/O（同时实现 `io.Reader` 和 `io.Writer`） |
| 6 | 泛型用最紧约束 | map 键用 `comparable`，排序用自定义接口 |
| 7 | `unsafe.Pointer` 仅走 6 种合法模式 | 绝不用 `uintptr` 变量跨语句存储 |
| 8 | `weak.Pointer[T]`（1.24+）做缓存 | 允许 GC 回收条目 |

---

## 切片内部

切片是 3 字头部：指针、长度、容量。多个切片可共享 backing array。

### 容量增长

- < 256 元素：容量翻倍
- >= 256 元素：约增长 25%（`newcap += (newcap + 3*256) / 4`）
- 每次增长拷贝整个 backing array——O(n)

### 预分配

```go
// 已知精确大小
users := make([]User, 0, len(ids))

// 已知近似大小
results := make([]Result, 0, estimatedCount)

// 批量 append 前预增长（Go 1.21+）
s = slices.Grow(s, additionalNeeded)
```

### `slices` 包（Go 1.21+）

关键函数：`Sort`/`SortFunc`、`BinarySearch`、`Contains`、`Compact`、`Grow`。`Clone`、`Equal`、`DeleteFunc` 见 `harness convention safety`。

---

## Map 内部

Map 是含 8 条目桶和溢出链的哈希表，是引用类型——赋值拷贝指针而非数据。

```go
m := make(map[string]*User, len(users)) // 填充时避免 rehash
```

### `maps` 包（Go 1.21+）

| 函数 | 用途 |
|---|---|
| `Collect` (1.23+) | 从迭代器构建 map |
| `Insert` (1.23+) | 从迭代器插入条目 |
| `All` (1.23+) | 遍历所有条目 |
| `Keys`, `Values` | 键/值的迭代器 |

`Clone`、`Equal`、排序遍历见 `harness convention safety`。

---

## 数组

定长、值类型，赋值时完整拷贝。用于编译期已知大小：

```go
type Digest [32]byte           // 定长，值类型
var grid [3][3]int             // 多维
cache := map[[2]int]Result{}   // 数组可比较——可作 map 键
```

其余场景优先切片——数组不能增长且按值传递（大尺寸开销大）。

---

## container/ 标准库

| 包 | 数据结构 | 最佳场景 |
|---|---|---|
| `container/list` | 双向链表 | LRU 缓存、频繁中间插入/删除 |
| `container/heap` | 最小堆（优先队列） | Top-K、调度、Dijkstra |
| `container/ring` | 环形缓冲 | 滑动窗口、轮询 |
| `bufio` | 缓冲读写/scanner | 小读写的高效 I/O |

容器类型用 `any`（无类型安全）——考虑泛型包装。

---

## strings.Builder vs bytes.Buffer

纯字符串拼接用 `strings.Builder`（`String()` 免拷贝），需要 `io.Reader` 或字节操作时用 `bytes.Buffer`。两者都支持 `Grow(n)`。

---

## 泛型容器（Go 1.18+）

```go
type Set[T comparable] map[T]struct{}

func (s Set[T]) Add(v T)          { s[v] = struct{}{} }
func (s Set[T]) Contains(v T) bool { _, ok := s[v]; return ok }
```

---

## 指针类型

| 类型 | 场景 | 零值 |
|---|---|---|
| `*T` | 常规间接引用、可变、可选值 | `nil` |
| `unsafe.Pointer` | FFI、底层内存布局（仅 6 种 spec 模式） | `nil` |
| `weak.Pointer[T]` (1.24+) | 缓存、规范化、弱引用 | N/A |

---

## 拷贝语义速查

| 类型 | 拷贝行为 | 独立性 |
|---|---|---|
| `int`, `float`, `bool`, `string` | 值（深拷贝） | 完全独立 |
| `array`, `struct` | 值（深拷贝） | 完全独立 |
| `slice` | 头部拷贝，backing array 共享 | 用 `slices.Clone` |
| `map` | 引用拷贝 | 用 `maps.Clone` |
| `channel` | 引用拷贝 | 同一 channel |
| `*T`（指针） | 地址拷贝 | 同一底层值 |
| `interface` | 值拷贝（类型+值对） | 取决于持有类型 |

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| 循环内增长切片不预分配 | 每次增长拷贝整个 backing array——O(n)。用 `make([]T, 0, n)` 或 `slices.Grow` |
| 切片够用却用 `container/list` | 链表缓存局部性差（每个节点独立堆分配）。先 benchmark |
| 纯字符串拼接用 `bytes.Buffer` | Buffer 的 `String()` 拷贝底层字节。`strings.Builder` 免此拷贝 |
| `unsafe.Pointer` 存为跨语句的 `uintptr` | GC 可能在语句间移动对象——`uintptr` 成悬空引用 |
| map 存大结构体值（拷贝开销） | map 访问拷贝整个值。大值类型用 `map[K]*V` 避免拷贝 |

---

## 交叉引用

- 见 `harness convention performance` 了解 struct 字段对齐、内存布局优化、缓存局部性
- 见 `harness convention safety` 了解 nil map/slice 陷阱、append 别名、防御性拷贝
- 见 `harness convention concurrency` 了解 channel、`sync.Map`、`sync.Pool`
- 见 `harness convention structs-interfaces` 了解结构体组合、嵌入、泛型 vs `any`
