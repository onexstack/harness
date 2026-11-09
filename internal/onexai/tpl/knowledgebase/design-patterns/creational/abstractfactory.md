# 抽象工厂 (Abstract Factory) — 创建型

## 意图 (Intent)
提供一个接口，创建**一族相关或相互依赖**的对象，而无需指定具体类。

## 适用场景 (When to use)
- 系统需在多个「产品族」间切换（如不同数据库方言、不同云厂商）。
- 一族对象必须配套使用，不能混搭。

## 不适用 / 反模式 (When NOT to use)
- 只有一个产品族 → 过度设计，直接用具体构造器。
- 产品族频繁新增产品类型 → 接口要改，改用 Builder 或 DI。

## Go 惯用实现 (Go Idiom)
```go
// 抽象工厂：一个接口产出整套相关对象。
type StoreFactory interface {
    NewUserStore() UserStore
    NewOrderStore() OrderStore
}

type MySQLFactory struct{ dsn string }
func (f MySQLFactory) NewUserStore() UserStore  { return &mysqlUserStore{dsn: f.dsn} }
func (f MySQLFactory) NewOrderStore() OrderStore { return &mysqlOrderStore{dsn: f.dsn} }

// 注入工厂，业务层无需知道具体存储实现。
type Service struct{ f StoreFactory }
func NewService(f StoreFactory) *Service { return &Service{f: f} }
```

## 交叉引用 (See also)
- [[factorymethod]]、[[builder]]
