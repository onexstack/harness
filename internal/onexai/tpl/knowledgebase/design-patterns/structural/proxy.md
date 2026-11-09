# 代理 (Proxy) — 结构型

## 意图 (Intent)
为对象提供一个替身/占位，控制对其访问：延迟加载、访问控制、远程调用。

## 适用场景 (When to use)
- 延迟初始化昂贵对象（lazy）。
- 访问控制/鉴权，或在远程调用前加本地代表（stub）。

## 不适用 / 反模式 (When NOT to use)
- 只想叠加日志/重试等职责 → 用 Decorator 更贴合。
- 无实际控制需求 → 直接持有实现即可。

## Go 惯用实现 (Go Idiom)
```go
type Image interface {
    Display()
}

type RealImage struct{ path string }
func (r RealImage) Display() { fmt.Println("loading", r.path) }

// LazyProxy：直到首次调用才加载真实对象。
type LazyProxy struct {
    path string
    real *RealImage
}
func (p *LazyProxy) Display() {
    if p.real == nil {
        p.real = &RealImage{path: p.path}
    }
    p.real.Display()
}
```

## 交叉引用 (See also)
- [[decorator]]、[[adapter]]
