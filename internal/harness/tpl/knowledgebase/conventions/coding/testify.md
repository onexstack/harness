---
use: testify
title: Testify Conventions
short: 'Get testify conventions: assert vs require, mock expectations and matchers, suite lifecycle, advanced assertions like Eventually and JSONEq'
group: Coding Standards
---



The specification documents have been processed into AI-friendly content

# Testify Conventions (testify 测试断言规范)

testify 用可读的断言、mock 与 suite 补强 Go 的 `testing` 包。它**不替代** `testing`——始终用 `*testing.T` 作为入口。

## assert vs require

两者提供相同断言，区别在失败行为：

- **assert**：记录失败、继续执行——一次性看到所有失败
- **require**：调 `t.FailNow()`——用于前置条件，继续执行会 panic 或误导时

用 `assert.New(t)` / `require.New(t)` 提升可读性，命名为 `is` 和 `must`：

```go
func TestParseConfig(t *testing.T) {
    is := assert.New(t)
    must := require.New(t)

    cfg, err := ParseConfig("testdata/valid.yaml")
    must.NoError(err)    // 解析失败即停——cfg 会是 nil
    must.NotNil(cfg)

    is.Equal("production", cfg.Environment)
    is.Equal(8080, cfg.Port)
    is.True(cfg.TLS.Enabled)
}
```

**规则**：`require` 用于前置条件（setup、错误检查），`assert` 用于断言验证。切勿随意混用。

---

## 核心断言

```go
is := assert.New(t)

// 相等
is.Equal(expected, actual)              // DeepEqual + 精确类型
is.NotEqual(unexpected, actual)
is.EqualValues(expected, actual)        // 先转换为公共类型
is.EqualExportedValues(expected, actual)

// Nil / Bool / 空
is.Nil(obj)                  is.NotNil(obj)
is.True(cond)                is.False(cond)
is.Empty(collection)         is.NotEmpty(collection)
is.Len(collection, n)

// 包含（字符串、切片、map 键）
is.Contains("hello world", "world")
is.Contains([]int{1, 2, 3}, 2)
is.Contains(map[string]int{"a": 1}, "a")

// 比较
is.Greater(actual, threshold)     is.Less(actual, ceiling)
is.Positive(val)                  is.Negative(val)
is.Zero(val)

// 错误
is.Error(err)                     is.NoError(err)
is.ErrorIs(err, ErrNotFound)      // 遍历错误链
is.ErrorAs(err, &target)
is.ErrorContains(err, "not found")

// 类型
is.IsType(&User{}, obj)
is.Implements((*io.Reader)(nil), obj)
```

**参数顺序**：始终 `(expected, actual)`——交换会产生反向 diff 输出。

---

## 进阶断言

```go
is.ElementsMatch([]string{"b", "a", "c"}, result)             // 无序比较
is.InDelta(3.14, computedPi, 0.01)                            // 浮点容差
is.JSONEq(`{"name":"alice"}`, `{"name": "alice"}`)             // 忽略空白/键顺序
is.WithinDuration(expected, actual, 5*time.Second)
is.Regexp(`^user-[a-f0-9]+$`, userID)

// 异步轮询
is.Eventually(func() bool {
    status, _ := client.GetJobStatus(jobID)
    return status == "completed"
}, 5*time.Second, 100*time.Millisecond)

// 带丰富断言的异步轮询
is.EventuallyWithT(func(c *assert.CollectT) {
    resp, err := client.GetOrder(orderID)
    assert.NoError(c, err)
    assert.Equal(c, "shipped", resp.Status)
}, 10*time.Second, 500*time.Millisecond)
```

---

## testify/mock

Mock 接口以隔离被测单元。嵌入 `mock.Mock`，用 `m.Called()` 实现方法，始终用 `AssertExpectations(t)` 验证。

关键匹配器：`mock.Anything`、`mock.AnythingOfType("T")`、`mock.MatchedBy(func)`。调用修饰符：`.Once()`、`.Times(n)`、`.Maybe()`、`.Run(func)`。

---

## testify/suite

suite 用共享的 setup/teardown 聚合相关测试。

### 生命周期

```
SetupSuite()    → 所有测试前一次
  SetupTest()   → 每个测试前
    TestXxx()
  TearDownTest() → 每个测试后
TearDownSuite() → 所有测试后一次
```

### 示例

```go
type TokenServiceSuite struct {
    suite.Suite
    store   *MockTokenStore
    service *TokenService
}

func (s *TokenServiceSuite) SetupTest() {
    s.store = new(MockTokenStore)
    s.service = NewTokenService(s.store)
}

func (s *TokenServiceSuite) TestGenerate_ReturnsValidToken() {
    s.store.On("Save", mock.Anything, mock.Anything).Return(nil)
    token, err := s.service.Generate("user-42")
    s.NoError(err)
    s.NotEmpty(token)
    s.store.AssertExpectations(s.T())
}

// 必需的启动器
func TestTokenServiceSuite(t *testing.T) {
    suite.Run(t, new(TokenServiceSuite))
}
```

Suite 方法（如 `s.Equal()`）行为同 `assert`。要 `require` 语义：`s.Require().NotNil(obj)`。

---

## Common Mistakes (常见错误)

- **忘记 `AssertExpectations(t)`** — mock 期望未经验证静默通过
- **`is.Equal(ErrNotFound, err)`** — 对包装后的错误失败。用 `is.ErrorIs` 遍历错误链
- **交换参数顺序** — testify 假设 `(expected, actual)`，交换产生反向 diff
- **用 `assert` 做守卫** — 失败后测试继续，在 nil 解引用处 panic。用 `require`
- **缺 `suite.Run()`** — 没有启动器函数，零测试静默执行
- **比较指针** — `is.Equal(ptr1, ptr2)` 比较地址。解引用或用 `EqualExportedValues`

---

## Linter

用 `testifylint` 捕获错误参数顺序、assert/require 误用等。见 `harness convention lint`。

---

## 交叉引用

- 见 `harness convention testing` 了解通用测试模式、表驱动测试、CI
- 见 `harness convention lint` 了解 testifylint 配置
