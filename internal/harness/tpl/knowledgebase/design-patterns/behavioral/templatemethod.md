# 模板方法 (Template Method) — 行为型

## 意图 (Intent)
在父类型定义算法骨架，把可变步骤留给具体类型覆盖（钩子方法）。

## 适用场景 (When to use)
- 流程固定，部分步骤因场景而异（数据处理、请求处理、测试生命周期）。
- 消除跨实现的重复骨架代码。

## 不适用 / 反模式 (When NOT to use)
- 骨架不稳定、频繁变动 → 继承式模板会脆化，改用组合。
- 可变点只有一个 → 直接传函数/接口即可。

## Go 惯用实现 (Go Idiom)
```go
// Go 无继承：用接口 + 嵌入组合模拟模板方法。
type Processor interface {
    Validate(in Input) error // 钩子：可变步骤
    Run(in Input) (Output, error)
}

type baseProcessor struct{ p Processor } // 嵌入接口，由具体实现覆盖

func (b baseProcessor) Process(in Input) (Output, error) { // 骨架
    if err := b.p.Validate(in); err != nil {
        return Output{}, err
    }
    return b.p.Run(in)
}
```

## 交叉引用 (See also)
- [[strategy]]、`harness convention structs-interfaces`（组合优于继承）
