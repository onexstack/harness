# 注册表 (Registry) — 行为型

## 意图 (Intent)
用 map 按名字/类型注册工厂或实例，运行时按需查表创建/获取，避免大 switch。

## 适用场景 (When to use)
- 插件化：按 key 动态发现实现，扩展时无需改分发代码。
- 替换简单工厂里会不断增长的大 `switch`。

## 不适用 / 反模式 (When NOT to use)
- 类型静态且少 → 直接 switch 即可，注册表反而间接。
- 注册表存可变单例 → 用 DI 更安全。

## Go 惯用实现 (Go Idiom)
```go
type Driver interface{ Open(dsn string) (Conn, error) }
type DriverFunc func(dsn string) (Conn, error)

var drivers = struct {
    sync.RWMutex
    m map[string]DriverFunc
}{m: make(map[string]DriverFunc)}

func Register(name string, fn DriverFunc) {
    drivers.Lock(); defer drivers.Unlock()
    drivers.m[name] = fn
}
func Open(name, dsn string) (Conn, error) {
    drivers.RLock(); defer drivers.RUnlock()
    fn, ok := drivers.m[name]
    if !ok {
        return nil, fmt.Errorf("unknown driver %q", name)
    }
    return fn(dsn)
}
```

## 交叉引用 (See also)
- [[simplefactory]]、[[factorymethod]]
