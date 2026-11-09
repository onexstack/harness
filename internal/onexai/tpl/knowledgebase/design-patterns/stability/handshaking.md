# 握手 (Handshaking) — 稳定性

## 意图 (Intent)
连接建立前，双方先交换能力/协议信息，确认兼容后再正式通信。

## 适用场景 (When to use)
- 客户端连接服务端先协商协议版本、认证、能力。
- 避免「先干活后发现不兼容」。

## 不适用 / 反模式 (When NOT to use)
- 协议固定、无版本协商需求 → 省去握手开销。
- 握手逻辑过重成为性能瓶颈。

## Go 惯用实现 (Go Idiom)
```go
// 连接后先发送/接收握手帧，确认协议版本。
conn, _ := net.Dial("tcp", addr)
defer conn.Close()

// 发送握手
fmt.Fprintf(conn, "HELLO version=1.0\n")
// 读取应答
line, err := bufio.NewReader(conn).ReadString('\n')
if err != nil || strings.TrimSpace(line) != "OK" {
    return fmt.Errorf("handshake failed: %q", line)
}
```

## 交叉引用 (See also)
- [[failfast]]、[[deadline]]
