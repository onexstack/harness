---
use: grpc
title: gRPC Conventions
short: 'Get gRPC conventions: proto organization, server/client implementation, interceptors, status code errors, TLS/mTLS, bufconn testing, streaming RPCs'
group: API & Error Handling
---



The specification documents have been processed into AI-friendly content

# Go gRPC Conventions (gRPC 规范)

gRPC 是微服务间通信的主流方案。把 gRPC 视为纯传输层——与业务逻辑分离。官方实现是 `google.golang.org/grpc`。本规范覆盖 proto 组织、服务端/客户端实现、拦截器、状态码错误处理、TLS/mTLS、流式 RPC 与测试。

## 依赖与工具

| 关注点 | 包 / 工具 |
|---|---|
| 服务定义 | `protoc` 或 `buf` + `.proto` 文件 |
| 代码生成 | `protoc-gen-go`、`protoc-gen-go-grpc` |
| 错误处理 | `google.golang.org/grpc/status` + `codes` |
| 拦截器 | `grpc.ChainUnaryInterceptor`、`grpc.ChainStreamInterceptor` |
| 测试 | `google.golang.org/grpc/test/bufconn` |
| TLS / mTLS | `google.golang.org/grpc/credentials` |
| 健康检查 | `google.golang.org/grpc/health` |

---

## Mandatory Rules (强制规范)

| # | Rule | Details |
|---|---|---|
| 1 | proto 按领域分版本目录 | `proto/user/v1/`，用 `buf generate` 或 `protoc` 生成 |
| 2 | RPC 参数用 Request/Response 包装消息 | 裸类型（如 `string`）无法向后兼容地加字段 |
| 3 | 服务端实现健康检查服务 | `grpc_health_v1`，K8s 探针依赖它判断就绪 |
| 4 | 错误必须用 `status.Error` + 具体 code | 裸 `error` 会变成 `codes.Unknown`，客户端无法决定重试/降级 |
| 5 | 客户端每次调用必须设 deadline | `context.WithTimeout`，否则慢上游会无限挂起 goroutine |
| 6 | 复用连接 | gRPC 在单条 HTTP/2 连接上多路复用；每次新建连接浪费 TCP/TLS 握手 |
| 7 | 生产环境必须启用 TLS | 凭证走 metadata；服务间用 mTLS 或服务网格（Istio/Linkerd） |
| 8 | 生产环境禁用 reflection | reflection 暴露完整 API 面，攻击者可枚举所有方法 |

---

## Proto 文件组织

按领域分版本目录，始终用 Request/Response 包装消息：

```proto
// proto/user/v1/user.proto
syntax = "proto3";

package user.v1;

service UserService {
  rpc GetUser(GetUserRequest) returns (GetUserResponse);
}

message GetUserRequest {
  string user_id = 1;
}

message GetUserResponse {
  User user = 1;
}
```

---

## 服务端实现

```go
srv := grpc.NewServer(
    grpc.ChainUnaryInterceptor(loggingInterceptor, recoveryInterceptor),
)
pb.RegisterUserServiceServer(srv, svc)
healthpb.RegisterHealthServer(srv, health.NewServer())

go srv.Serve(lis)

// 收到关闭信号时优雅停机：先 GracefulStop 排空在途 RPC，超时回退到 Stop
stopped := make(chan struct{})
go func() { srv.GracefulStop(); close(stopped) }()
select {
case <-stopped:
case <-time.After(15 * time.Second):
    srv.Stop()
}
```

### 拦截器模式

拦截器承载横切关注点（日志、鉴权、恢复），保持业务逻辑干净：

```go
func loggingInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
    start := time.Now()
    resp, err := handler(ctx, req)
    slog.InfoContext(ctx, "grpc request handled",
        "method", info.FullMethod,
        "duration", time.Since(start),
        "code", status.Code(err),
    )
    return resp, err
}
```

---

## 客户端实现

```go
conn, err := grpc.NewClient("dns:///user-service:50051",
    grpc.WithTransportCredentials(creds),
    grpc.WithDefaultServiceConfig(`{
        "loadBalancingPolicy": "round_robin",
        "methodConfig": [{
            "name": [{"service": ""}],
            "timeout": "5s",
            "retryPolicy": {
                "maxAttempts": 3,
                "initialBackoff": "0.1s",
                "maxBackoff": "1s",
                "backoffMultiplier": 2,
                "retryableStatusCodes": ["UNAVAILABLE"]
            }
        }]
    }`),
)
client := pb.NewUserServiceClient(conn)
```

- 复用连接：gRPC 在单条 HTTP/2 连接上多路复用 RPC
- 每次调用设 deadline：`context.WithTimeout`
- 无头 K8s 服务用 `round_robin` + `dns:///` scheme
- 通过 `metadata.NewOutgoingContext` 传递 metadata（鉴权 token、trace ID）

---

## 错误处理

始终用 `status.Error` 返回具体 code——裸 `error` 会变成 `codes.Unknown`，客户端无法据此决策。

| Code | 使用场景 |
|---|---|
| `InvalidArgument` | 输入格式错误（缺字段、格式错） |
| `NotFound` | 实体不存在 |
| `AlreadyExists` | 创建失败，实体已存在 |
| `PermissionDenied` | 调用方无权限 |
| `Unauthenticated` | 缺少或无效 token |
| `FailedPrecondition` | 系统不在所需状态 |
| `ResourceExhausted` | 限流或配额超限 |
| `Unavailable` | 瞬时故障，可安全重试 |
| `Internal` | 未预期 bug |
| `DeadlineExceeded` | 超时 |

```go
// ✗ 错误 — 客户端得到 codes.Unknown，无法决定是否重试
return nil, fmt.Errorf("user not found")

// ✓ 正确 — 具体 code 让客户端采取正确动作
if errors.Is(err, ErrNotFound) {
    return nil, status.Errorf(codes.NotFound, "user %q not found", req.UserId)
}
return nil, status.Errorf(codes.Internal, "lookup failed: %v", err)
```

字段级校验错误用 `errdetails.BadRequest` + `status.WithDetails` 附加。

---

## 流式 RPC

| 模式 | 使用场景 |
|---|---|
| 服务端流 | 服务端发序列（日志尾部、结果集） |
| 客户端流 | 客户端发序列，服务端回一次（文件上传、批量） |
| 双向流 | 双方独立发送（聊天、实时同步） |

优先用流式而非大单条消息——避免单条消息大小限制并降低内存压力。

```go
func (s *server) ListUsers(req *pb.ListUsersRequest, stream pb.UserService_ListUsersServer) error {
    for _, u := range users {
        if err := stream.Send(u); err != nil {
            return err
        }
    }
    return nil
}
```

---

## 测试

用 `bufconn` 建立内存连接，完整走 gRPC 栈（序列化、拦截器、metadata）而无需网络开销。始终测试错误场景返回预期的 gRPC status code。

---

## 性能

| 设置 | 用途 | 典型值 |
|---|---|---|
| `keepalive.ServerParameters.Time` | 空闲连接 ping 间隔 | 30s |
| `keepalive.ServerParameters.Timeout` | ping ack 超时 | 10s |
| `grpc.MaxRecvMsgSize` | 覆盖 4 MB 默认值（大 payload） | 16 MB |
| 连接池 | 高负载流式的多连接 | 4 连接 |

大多数服务不需要连接池——先 profile 再加复杂度。

---

## Common Mistakes (常见错误)

| 错误 | 修复 |
|---|---|
| 返回裸 `error` | 变成 `codes.Unknown`，客户端无法决策。用 `status.Errorf` + 具体 code |
| 客户端调用无 deadline | 慢上游无限挂起。始终 `context.WithTimeout` |
| 每次请求新建连接 | 浪费 TCP/TLS 握手。创建一次复用，HTTP/2 多路复用 RPC |
| 生产启用 reflection | 攻击者可枚举所有方法。仅 dev/staging 启用 |
| 所有错误都用 `codes.Internal` | 错误 code 破坏客户端重试逻辑。`Unavailable` 触发重试，`InvalidArgument` 不触发 |
| RPC 参数用裸类型 | 无法给 `string` 加字段。用包装消息实现向后兼容演进 |
| 缺少健康检查服务 | K8s 无法判断就绪，部署时杀死 pod |
| 忽略 context 取消 | 调用方放弃后长操作仍在继续。检查 `ctx.Err()` |

---

## 交叉引用

- 见 `harness convention context` 了解 deadline 与取消模式
- 见 `harness convention error-return` 了解 gRPC 错误到 Go 错误的映射
- 见 `harness convention observability` 了解 gRPC 拦截器（日志、追踪、指标）
- 见 `harness convention testing` 了解 bufconn 测试
