# 原型 (Prototype) — 创建型

## 意图 (Intent)
用「克隆已有实例」代替「重新 new」，避免昂贵或复杂的初始化。

## 适用场景 (When to use)
- 对象创建成本高（含网络/磁盘加载）但复制便宜。
- 需要基于模板批量生产略有差异的对象。

## 不适用 / 反模式 (When NOT to use)
- 对象带外部资源句柄（连接、fd）→ 浅拷贝会共享状态，需深拷贝或重新初始化。
- 简单值对象直接构造即可。

## Go 惯用实现 (Go Idiom)
```go
type Template struct {
    Name    string
    Headers map[string]string
}

// Clone 返回独立副本（深拷贝 map）。
func (t Template) Clone() Template {
    h := make(map[string]string, len(t.Headers))
    for k, v := range t.Headers {
        h[k] = v
    }
    return Template{Name: t.Name, Headers: h}
}

// 模板克隆后微调，避免重复构造。
base := Template{Name: "base", Headers: map[string]string{"X-A": "1"}}
derived := base.Clone()
derived.Name = "derived"
```

## 交叉引用 (See also)
- [[objectpool]]（复用实例而非克隆）
