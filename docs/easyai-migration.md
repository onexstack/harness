# easyai 能力迁移决策记录

2026-10-27 对 `easyai`（`code.feizaonet.com/easyai`）做了一轮能力评估，结论是
**它的领域模型基本不该迁到 onexai**。这份文档记录裁决与理由，避免同一轮讨论重复发生。
改动相关设计前请先读。

## 一、结论

easyai 的每个一等资源都假设了一个 **onexai 刻意不拥有的数据面**：自建向量库、自建推理
Worker、自建 batch Job、自建数据集版本库。把资源模型搬过来，得到的不是能力，而是两套
真相源、一批没有消费方的 CRD，以及 easyai 自带的运维面。

它的工程模式 onexai 也已经有了：`ControllerDescriptor` + feature gate、运行时 SSA 健康
上报、`astore` 快照缓存、status/conditions 约定。easyai 在这些方面反而是半成品。

## 二、easyai 是什么

K8s API 风格的 LLMOps 平台原型：自建 aggregated apiserver + etcd + controller-runtime，
22 个 CRD kind / 6 个 group，外加 Gin BFF。带 KubeAGI（arcadia）与 onex 血统。

成熟度需要打折：controller-manager 只注册 5 个 controller（其余被注释）、GraphQL 未挂载、
usercenter 无入口、`eai-ratelimit`/`eai-agent`/EasyML 只有 README、`Miner`/`MinerSet`/`Chain`
是未注册进 scheme 的区块链遗留。**不能按 README 当能力清单。**

### 资源定级：easyai 没有体系

- 唯一真实机制是 `Worker.spec.resources`（`corev1.ResourceRequirements`，实际只消费
  `limits` 的 cpu/memory/`nvidia.com/gpu`）+ `spec.matchExpressions`（转 NodeAffinity）。
- GPU 只有卡数，没有型号/显存字段；型号靠用户自己写节点标签。
- 没有 tier / flavor / priorityClass / QoS / SLA / 抢占 / 队列，也没有用户套餐、租户配额、计费。
- `minerType`（`S1.SMALL1/SMALL2`）名义存在，但 scheme 未注册、无 REST storage、无 controller。
- 唯一的"分级"是检索 `ScoreThreshold`（0.3）与评测 `tolerance_threshold`，评的是质量不是资源。

所以"资源定级"这一项没有可迁移物。onexai 真正缺的是**档位 + 配额**（现有
`agent.daily-quota` / `daily-token-quota` 是部署级全局值，按 senderID 计数，没有档位维度），
那是 onexai 自身的缺口，应单独立项，不该挂在迁移名下。

## 三、裁决表

判断标准：有明确消费方、复用现有执行缝、不引入第二真相源。

| easyai 能力 | 裁决 | 理由 |
|---|---|---|
| `Model.Type/Modalities/Dimensions/Pricing/Fallbacks/Source` | 不迁 | 无消费方：KB 走外部平台、rerank 未落地、没有计费系统 |
| `Model.ContextWindow` | 可选（价值小） | 只值一个配置项，不值得为它动 CRD |
| OpenAI `/openai/v1/models` | 不做（观望） | 现有 `/v1/models` 内部够用；改语义会破坏管理客户端 |
| `Datasource/Dataset/VersionedDataset/VectorStore/DocumentLoader` | 不迁 | 第二真相源；Dify/RAGFlow 已承担解析、向量化、检索 |
| `evaluation.RAG`（phase 状态机 + RAGAS） | 不迁（平台侧） | 无消费方；真要做先做 CLI 离线脚本，成本差一个数量级 |
| `Application` DAG（`nodes`/`nextNodeName`） | 不迁 | 与 eino/agent 编排重叠，属于另一条产品线 |
| `MultiQueryRetriever` / `MergerRetriever` | 无需迁移 | `internal/agent/pkg/kbtool/multiquery.go` 已有 RRF 融合 |
| `Worker`（Replicas/Resources/NodeSelector/PVC/镜像） | 不迁 | onexai 不托管推理负载 |
| internal/external version + conversion | 不迁 | 只有 v1alpha1，没有第二版本需求 |
| `Miner/MinerSet/Chain/ChargeRequest` | 不迁 | 未注册的 legacy |

## 四、被否项的具体理由

- **KB 数据侧**：onexai 的 `KnowledgeBase` 是 `{platform, datasetID, scoreThreshold, topK}`
  的薄壳，检索由 `kbtool.Retriever` 转发给 Dify/RAGFlow。迁数据侧必须补 `Ingestor`
  （当前不存在）和各平台写入适配，而这些平台本身就有数据集/文件/版本概念。收益只是
  "在 onexai 里再包一层"，成本是长期双写。
- **评测**：`internal/agent/pkg/kbtool/grader.go` 只有 coverage 判定，不是 RAGAS；补齐八项
  指标 + judge + 报告 + 状态机是独立工程。当前没有消费方，也没有评测基线要求。
- **DAG**：agent 已经用 eino 图执行 + per-run context + 工具中间件；再造一套 Workflow
  编译层会违反「per-run 状态走 context」「工具错误由最外层中间件转文本」等不变量，并产生
  第二套执行语义。
- **模型目录其余字段**：`Type=embedding/reranking` 没有消费者（向量化在外部平台）；
  `Pricing` 没有计费系统；`Fallbacks` 与现有 `agent.fallback-model` 重叠；
  `Source/HuggingFaceRepo` 假定模型工件存放在 onexai，实际不是。
- **Worker/GPU**：复制 `Replicas/Resources/NodeSelector/PVC/LoaderImage` 等于把 onexai
  变成推理平台，与当前定位冲突。

## 五、触发条件

| 能力 | 重新评估的前提 |
|---|---|
| KB 数据侧 | 产品明确要求「数据自持/版本化」，且 Dify/RAGFlow 的 API 无法满足 |
| RAG 评测 | 需要持续质量回归，且有固定测试集与负责人 |
| Workflow DAG | 有可视化多节点工作流的产品需求，且 eino 图无法直接表达 |
| 模型目录扩展字段 | 出现 embedding/rerank 自建、多模态路由或计费需求 |
| 档位配额 | 业务侧开始按 free/vip 售卖（OneX 平台已有档位，agent 侧配额仍是全局统一） |

## 六、顺带修正

`internal/agent/biz/v1/agent/agent.go` 的 `chargeQuota` / `checkTokenQuota` 注释曾声称
"SRE 豁免"，但代码没有任何豁免分支。注释已按实际行为改正；豁免若要做，应和档位配额一起
落地，而不是在这里加一个硬编码角色判断。
