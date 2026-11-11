# harness create 能力丰富方向

> 本文梳理 `harness create` 脚手架在企业应用开发中可进一步丰富的能力，
> 包括「纵深能力」「服务类型」「代码类型」「manifests」四个维度。

## 一、现状盘点（已覆盖的能力）

`harness create` 当前已经相当完整，覆盖：

- **6 类服务脚手架**：webserver / mcpserver / jobserver / mqserver / clitool / console
- **声明式平台**：declserver / crd / controller-manager / controller
- **Operator**：operator / operator-api
- **配套能力**：10 种 Web 框架、5 种存储、鉴权中间件（authn/authz）、OTel 埋点、多部署形态（systemd/docker/k8s）

骨架已经很好，缺的主要是**企业高频的"纵深能力"**。

关键发现：`known.go` 里其实已经定义了不少"规划中但注释掉"的能力，是**低成本的快速补齐项**：

| 已定义常量 | 状态 |
|---|---|
| `redis` / `mongo` / `etcd` 存储 | 常量在，`available.go` 中被注释 |
| `eureka` / `consul` / `nacos` 注册中心 | 常量在，被注释 |
| `nsq` MQ | 常量在，被注释 |
| `oss` clients（对象存储） | project.yaml 中注释占位 |

---

## 二、纵深能力增强（按企业开发频率分梯队）

### 第一梯队 —— 最高频，几乎每个企业项目都要

**1. Redis 存储 + 缓存/分布式锁/会话层**

企业里 Redis 是标配。建议不只是把 `StorageTypeRedis` 打开，而是配套生成：缓存封装（cache-aside）、分布式锁（`SetNX`/Redlock）、幂等键、会话存储模板。这在现有 `store/` 抽象下很容易作为新的 store 实现插入。

**2. 认证鉴权纵深（现仅 JWT 基础版）**

现有 `withUser` 生成的 authn/authz 是基础版。企业真正缺的是：
- **OAuth2 / OIDC / 企业 SSO**（对接统一登录中心、CAS、LDAP）
- **多租户隔离**（tenant 字段 + 数据行级隔离）
- **RBAC + 数据权限**（角色、菜单、数据域 scope）

这些是"中台/后台管理"类项目的必选项。

**3. API 网关服务类型**

目前只有 webserver 直连。微服务化后网关是独立服务（路由、限流、鉴权、聚合、灰度）。建议新增 `create gateway`（可复用 gin 脚手架 + 路由表模板）。

**4. 限流 / 熔断 / 降级中间件**

高并发下这是第一道防线。当前 middleware 目录有 authn/authz/requestid/header，但**缺限流（令牌桶/滑动窗口）、熔断（circuit breaker）、降级、超时控制**。可直接作为新 middleware 模板注入到所有框架。

### 第二梯队 —— 常见，按项目类型按需

**5. GraphQL（gqlgen）**

企业里 API 聚合场景、前端灵活取数场景越来越多。现有 10 种框架全是 REST/gRPC，可加 `graphql` 作为新的 web-framework 选项。

**6. 配置中心接入**

现在只有服务注册中心（polaris），**没有配置中心**。Apollo/Nacos Config 是治理标配。建议在 `serviceRegistry` 之外加 `configCenter` 维度（apollo/nacos/etcd）。

**7. Vue3 前端 + 后台管理低代码 CRUD**

`console` 只有 React。国内大量企业用 **Vue3 + Element Plus**；同时"后台管理列表页 + 增删改查 + 权限菜单"是**最高频的重复劳动**，值得做一个"基于 model/proto 生成 CRUD 前端页面"的低代码能力（对标现有 `create api` 的后端侧，补一个前端侧）。

**8. Helm Chart + GitOps + CI/CD 模板**

部署形态有 systemd/docker/k8s，但缺**可发布的标准交付物**：Helm Chart 生成、ArgoCD/Flux GitOps 目录、GitHub Actions / GitLab CI 流水线模板（`convention_ci` 里已有规范，落地成脚手架）。

**9. 可观测性纵深**

`withOTel` 目前只埋点。缺：Prometheus 指标 + Grafana Dashboard 模板、日志采集（Loki/EFK）配置、告警规则、以及**结构化日志样板**（对齐 `convention_slog`/`logging` 规范）。

**10. 搜索引擎**

Elasticsearch 在搜索、日志检索、模糊查询场景很常见，可作为 `storageType` 补充或独立 `clients` 生成。

### 第三梯队 —— 特定场景，做成可选模块

**11. 分布式调度平台**（xxl-job 风格，现有 jobserver cronjob 偏单机简单版）
**12. 通知/推送中台**（已有 feishu 集成，可泛化为统一 notify：邮件/短信/IM/Webhook）
**13. 文件/对象存储服务**（OSS/S3 封装，`clients: oss` 已有占位）
**14. 工作流 / 规则引擎**（BPMN / 规则编排）
**15. 测试纵深**：集成测试、e2e（playwright）、压测（k6）脚手架、契约测试
**16. 合规类**：审计日志、数据脱敏、操作留痕

---

## 三、服务类型（Service Types）

当前 9 种：webserver / mcpserver / jobserver / mqserver / clitool / console / declserver / controller-manager / operator。对照 onex 参考项目与微服务治理，缺这些：

| 建议新增 | 说明 | 复用基础 |
|---|---|---|
| **`create gateway`** | API 网关（路由/限流/鉴权/聚合/灰度），微服务化后几乎必建 | gin/grpc 脚手架 + 路由表模板 |
| **`create bff`** | Backend-for-Frontend，多端聚合适配 | 网关子集 |
| **`create webhook`** | 回调接收服务（签名校验、幂等、重试、投递队列），对接第三方支付/审批/IM 高频 | jobserver + mq 消费者 |
| **`create notify`** | 统一通知中台（邮件/SMS/IM/Webhook），已有 feishu 集成可泛化 | jobserver |
| **`create search`** | 搜索引擎服务（ES 索引/同步），日志检索、模糊查询场景 | webserver + 新 clients |
| **`create scheduler`** | 分布式调度平台（xxl-job 风格：任务注册/分片/失败重试），现有 cronjob 是单机版 | declserver(任务元数据) + jobserver(执行) |

其中 **gateway、webhook、scheduler** 是收益最高的三个，因为它们分别对应"服务入口""外部集成""定时任务"三个绕不开的企业场景。

---

## 四、代码类型（Code Types，`create X` 子命令）

当前 9 种：api / cmd / job / mq / mcp / micro / crd / controller / operator-api。真正缺的是**治理/基础设施类代码**——恰好这些 onexstack 都已提供底层包，只需生成接线代码：

| 建议新增 | 对应 onexstack 包（已存在！） | 当前状态 |
|---|---|---|
| **`create middleware`** | `pkg/middleware/gin\|grpc` | ❌ 只能生成内置的 authn/authz/requestid，无法自定义注入 |
| **`create cache` / `--with-cache`** | `pkg/flux`（带异步刷新的泛型缓存） | ❌ 完全未暴露 |
| **`create lock` / `--with-distlock`** | `pkg/distlock`（分布式锁） | ❌ 完全未暴露 |
| **`create i18n` / `--with-i18n`** | `pkg/i18n` | ❌ 仅前端 console 有 i18n，后端无 |
| **`create rbac` / 增强 `--with-user`** | `pkg/authz`（Casbin RBAC） | ⚠️ 中间件有 authz 占位，但未接 Casbin |
| **`create session` / 增强 token** | `pkg/authn/jwt/store/redis`（Redis token 存储） | ⚠️ 有 JWT，无 Redis 会话/吊销 |
| **`create migration`** | `pkg/db` + gorm | ❌ 无 DB migration 脚手架（只有 `gen-gorm-model` 命令） |
| **`create client`** | 生成的 typed clientset | ⚠️ 有 `clients` 占位（fake/oss），未落地 |
| **`create event`** | — | ❌ 领域事件/EventBus 发布订阅 |
| **`create test`** | `pkg/util/retry` 等 | ❌ 无集成测试/e2e/压测脚手架 |

**重点**：`distlock`、`flux`、`i18n`、`authz(Casbin)`、`redis token store` 这五样在 onexstack 里**已经实现**，`convention_onexstack` 目录里都有完整 API 签名，脚手架只需生成"接线"代码——这是成本最低、最符合「复用 onexstack 包」强制规范的补齐项。

---

## 五、Manifests（K8s 交付物）

当前只有：`Dockerfile`、`deployment.yaml`、`service.yaml`、`configmap`、nginx deployment。距离"开箱即上生产"缺一整套：

**部署编排**
- **Helm Chart**（values.yaml + templates 全套）——目前没有任何 helm 目录
- **Kustomize**（base/overlays 分层）
- **Ingress**（含 TLS、路径路由）
- **HPA**（水平伸缩）
- **PDB**（PodDisruptionBudget）
- **NetworkPolicy**（网络隔离）
- **ServiceAccount + RBAC**（最小权限）

**可观测性（`withOTel` 目前只埋点，不产交付物）**
- **ServiceMonitor**（Prometheus 抓取）
- **Grafana Dashboard + 告警规则**（对标 `convention_observability`）
- 日志采集（Loki/EFK）配置

**CI/CD + GitOps**（`convention_ci` 已有规范，但无脚手架落地）
- **GitHub Actions / GitLab CI** 流水线（build/test/lint/coverage/release，对应 `onex-commit`/`onex-review` 已有工具）
- **ArgoCD / Flux** GitOps 目录

**密钥治理**
- **SealedSecrets / ExternalSecrets** 模板

---

## 六、其他值得集成的

- **config 中心**：现在只有服务注册中心（polaris），缺配置中心维度（apollo/nacos/etcd）——治理标配。
- **限流/熔断中间件**：middleware 目录有 authn/authz/requestid/header/validator/defaulter，但**缺限流（令牌桶）、熔断（circuit breaker）、降级、超时**。
- **存储补齐**：`known.go` 已定义 `redis`/`mongo`/`etcd` 常量但 `available.go` 注释掉了——点亮成本极低。
- **前端 Vue3 低代码 CRUD**：console 只有 React；国内企业 Vue3 + Element Plus 需求大，"model/proto → CRUD 页面"生成能砍掉大量重复 UI。

---

## 七、建议的集成优先级

1. **点亮 onexstack 已有能力**：`distlock` / `flux` / `i18n` / `authz(Casbin)` / `redis token store` / `redis` 存储 —— 纯"接线"工作，ROI 最高，且符合「强制复用 onexstack 包」规范。
2. **补齐 manifests 全家桶**：Helm Chart + Ingress + HPA + ServiceMonitor + CI/CD + GitOps —— 让「能跑」变「能交付」。
3. **新增 3 个高频服务类型**：gateway / webhook / scheduler。
4. **新增 2 个高频代码类型**：migration / middleware（自定义注入）。
