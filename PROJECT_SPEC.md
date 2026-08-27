# 水体环境遗传物质靶标检测试验鉴证服务

## 项目目标

建设面向单一生物靶标水体检测试验的闭环服务。每个试验修订版冻结样本、孔位、引物批号、阈值和质控规则，随后接收分批荧光读数，确定性计算扩增阈值循环，校验空白、阳性、标准梯度和抑制对照，生成每份水样的检出、未检出或不确定结论，并封存可重放证据。后端使用 SQLite、固定精度计算、有界任务池、乐观并发与租约恢复；规划约 27 个生产 Go 文件、2520 行有效代码，分布于至少 6 个职责包。

## 端到端业务流程

1. 试验冻结：创建水样检测修订版，登记样本采集标识、靶标、三重复孔、提取空白、无模板空白、阳性对照、四级标准梯度和抑制对照，绑定引物批号、基线区间、荧光阈值及判据快照；校验孔位无重叠后生成不可变哈希。
2. 读数接入：冻结后携带期望版本开始接入，仪器客户端可乱序、并发分批上传各孔逐循环荧光读数。完全相同的数据合并计数，同键异值的全部变体隔离并形成证据，不以到达先后选择有效值。
3. 曲线量化：结束接入后创建唯一分析任务。任务从不可变快照重建各孔曲线，计算基线、校正荧光、连续越阈确认和固定精度阈值循环；缺失循环、早期越阈、冲突点或非有限读数均产生稳定孔级原因。
4. 质控裁决：先检查空白污染、阳性对照区间、标准梯度斜率与拟合度，再检查各样本抑制对照及重复孔。通过全局质控后，达到最少阳性重复数判为检出，零阳性且抑制正常判为未检出，其余判为不确定；关键对照失败使整次试验无效。
5. 证据封存与恢复：完成或无效的修订版可原子封存方案、原始读数摘要、曲线结果、质控原因、样本结论和事件序列。进程重启回收过期任务租约；历史重放只读取冻结输入，必须复现相同结果和证据哈希。

## 核心组件与职责

1. 试验修订与孔位服务：维护水样、靶标和不可变修订版，校验三重复孔及必需对照，冻结引物、基线、阈值和判据快照；创建、冻结及关键状态动作均支持幂等键和期望版本。
2. 荧光读数接入器：按修订版、仪器运行号、孔位、循环和通道归并读数，使用规范十进制定点数保存荧光；处理乱序、重复、冲突、循环缺失、越界和布局外孔位，并给出稳定接入统计。
3. 曲线量化器：以冻结基线周期的中位数校正荧光，要求连续多个循环达到阈值后确认越阈，通过相邻两点有理插值计算阈值循环；输出曲线有效性、越阈位置和算法版本。
4. 质控与样本裁决器：对标准梯度执行固定精度线性回归，检查斜率、拟合度、空白、阳性及抑制对照，再按重复孔共识生成样本结论和有序原因树。
5. 任务与状态机：用数据库唯一约束保证每个修订版仅有一个活动分析任务，通过有界工作池、租约、续期、取消、截止时间和比较交换协调分析发布；重启后从持久化快照重新计算。
6. 持久化与证据服务：使用纯 Go SQLite 驱动、外键、WAL 和嵌入式迁移保存输入、事件、任务及结果；先完整构造规范证据，再与封存事件原子提交，并提供哈希校验和只读重放。

## 领域规则与不变量

1. 修订版状态限定为 DRAFT、FROZEN、INGESTING、READY、ANALYZING、COMPLETED、INVALIDATED、CANCELLED、SUPERSEDED；后四种状态不可迁移，封存是终态上的幂等事件。
2. 开始接入、结束接入、分析、取消和封存同时要求 expected_version 与 Idempotency-Key。服务先查询幂等记录；同键同摘要重放原响应，同键异摘要返回 IDEMPOTENCY_CONFLICT，新键配过期版本返回 VERSION_CONFLICT。
3. 冻结后样本、孔位、引物批号、基线区间、阈值和判据禁止覆盖。新修订版只能复制历史快照后编辑；活动修订版正在接入或分析时不得被替代。
4. 每份水样必须恰有三个靶标重复孔和一个抑制对照孔；整版必须包含提取空白、无模板空白、阳性对照，以及不少于四个浓度等级且每级两个重复孔的标准梯度。一个孔只能承担一种冻结角色。
5. 荧光保存至 10^-6，阈值循环保存至 10^-6；输入精度超限、负循环号、非有限数值或量程越界时拒绝进入有效序列。相同业务键的不同载荷全部标记 CONFLICT，该孔不得通过曲线完整性检查。
6. 有效孔的循环必须从 1 连续至冻结最大循环数，不插值补点。完全重复只增加 duplicate_count；批次划分、文件顺序和并发到达顺序不得改变有效曲线。
7. 基线值为冻结基线区间荧光的中位数。校正值首次由低于阈值变为大于或等于阈值，且从该点起连续 confirm_cycles 个循环均不低于阈值时确认越阈；恰等于阈值视为达到，阈值循环用前后点有理线性插值并执行银行家舍入。
8. 标准梯度以冻结稀释级次为自变量、各有效重复孔阈值循环均值为因变量进行固定精度最小二乘回归。斜率和拟合度等于允许边界时通过；缺少任一级次或同级有效重复不足时全局质控失败。
9. 提取空白或无模板空白在 cutoff_cycle 前确认越阈即为空白污染；阳性对照必须在闭区间 positive_cq_min 至 positive_cq_max 内越阈。任一关键对照失败时终态为 INVALIDATED，且不发布样本检出结论。
10. 抑制量为样本抑制孔阈值循环减去冻结参考值。差值大于 inhibition_max_delta 或抑制孔无有效越阈时，该样本只能为 INCONCLUSIVE；差值恰等于上限仍视为正常。
11. 全局质控通过后，有效靶标重复孔中至少 detection_min_replicates 个在 max_detection_cq 以内越阈则为 DETECTED；零个越阈且抑制正常为 NOT_DETECTED；其他组合为 INCONCLUSIVE。
12. 原因优先级固定为显式取消或超时、关键对照失败、读数完整性、样本抑制、重复孔共识。原因按优先级、样本标识、孔位、循环和代码稳定排序。
13. 同一修订版最多一个 QUEUED 或 RUNNING 任务。取消与结果发布由包含 revision.version 的事务竞争；取消先提交则结果不可见，结果先提交则取消返回 ILLEGAL_TRANSITION。
14. 过期租约在总截止时间和最大尝试次数内重新入队，否则原子产生 CANCELLED 与 ANALYSIS_TIMEOUT。恢复计算不得使用未提交内存状态，并必须重新校验冻结输入哈希。
15. 证据采用固定字段顺序 UTF-8 JSON、规范十进制、UTC 纳秒和稳定数组排序计算 SHA-256；哈希排除数据库行号、租约持有者及重试次数。相同输入、算法版本和假时钟事件必须产生相同哈希。

## 数据模型与持久化

1. assay_revisions：保存修订编号、靶标、状态、乐观版本、方案哈希、算法版本、接入区间、终态及 sealed_at；冻结快照列由触发器和仓储层共同保护。
2. sample_snapshots：保存水样采集标识、提取批次、重复要求和抑制参考值；well_assignments 保存孔位、样本引用、角色、浓度级次、通道及引物批号。
3. criterion_snapshots：保存基线区间、荧光阈值、连续确认数、最大循环、各阈值边界、原因优先级和输出精度。
4. idempotency_records：以作用域、接口和幂等键唯一，保存请求摘要、稳定响应体、状态码和关联修订版。
5. fluorescence_variants：保存读数业务键、载荷摘要、规范定点值、校验状态和重复计数；同键多摘要时事务性地将所有变体改为 CONFLICT。
6. analysis_jobs 与 state_events：分别保存任务状态、attempt、租约、截止时间、进度及错误，以及修订版内连续事件序号、状态迁移、版本、原因和假时钟时刻。
7. curve_results：保存孔位基线、越阈点、阈值循环、完整性和稳定原因；standard_curve_results 保存回归样本、斜率、截距、拟合度和通过状态。
8. quality_results 与 sample_calls：保存全局及样本级规则结果、实测值、边界、单位、区间、结论和排序后的原因。
9. evidence_archives：保存 revision_id、manifest_version、规范清单 BLOB、SHA-256、长度和生成时刻；只有完整封存事务提交后才能读取。

## 公开接口

1. web/ 提供真实 TypeScript 与 Vite 试验工作台，可创建或复制修订版、配置孔位、冻结、上传 JSON 读数、结束接入、启动或取消分析、轮询进度、检查逐孔曲线结果与质控原因、封存并下载证据。依赖锁定精确版本，npm ci && npm run build 的产物由 Go embed 提供。
2. 方案接口：POST /api/assays 创建修订版，PUT /api/revisions/{id}/draft 更新草稿，POST /api/revisions/{id}:freeze 冻结，GET /api/revisions/{id} 返回快照、状态和版本。
3. 接入接口：POST /api/revisions/{id}:start-ingest，POST /api/revisions/{id}/fluorescence:batch，POST /api/revisions/{id}:finish-ingest；批次响应给出 accepted、duplicate、conflicted、rejected 计数及逐项稳定代码。
4. 任务接口：POST /api/revisions/{id}:analyze 创建或返回唯一任务，GET /api/jobs/{job_id} 返回状态和整数进度，POST /api/revisions/{id}:cancel 执行带版本取消。测试可注入工作池容量和假时钟。
5. 结果接口：GET /api/revisions/{id}/curves、/quality 和 /calls 返回稳定排序结果；POST /api/revisions/{id}:seal 原子封存，GET /api/revisions/{id}/evidence 下载完整证据，POST /api/revisions/{id}:replay 重算并比较哈希而不覆盖历史结果。
6. 错误统一为 error.code、error.category、error.retryable、error.message 和 error.details；存储繁忙、版本冲突、输入缺陷、质控失败及非法状态均有稳定代码，未提交的曲线、结论和证据不得被接口读取。

## 失败边界

1. 读数乱序、完全重复和同键冲突在业务键唯一约束下收敛；冲突使对应孔失效，不采用先到值，也不允许分析器补点。
2. 布局外孔位、循环越界、非有限值、过度精度及负荧光进入拒绝统计；JSON 解码层与归一化层分别校验，防止内部调用绕过边界。
3. 空白污染、阳性失效和标准梯度失败属于全局质控边界；抑制异常、重复孔分歧和单孔曲线缺陷保留为样本级证据。
4. 所有阈值比较使用规范定点数或有理中间值；边界相等、插值舍入和回归结果在不同处理器架构上保持一致。
5. 数据库繁忙或事务注入失败不得暴露部分批次、曲线、质控结果或证据；可重试错误保留幂等记录的明确提交语义。
6. 取消、完成、超时和封存均通过版本比较交换决胜，失败方获得稳定竞争结果，不能补偿覆盖已提交终态。
7. 重启仅回收 lease_until 不晚于假时钟的 RUNNING 任务；输入哈希不匹配、快照缺失或迁移版本不兼容时终止分析且不发布结果。
8. 证据先在内存完成规范化、长度及哈希校验，再单事务写入；BLOB、sealed_at 和封存事件必须同时可见或同时不存在。

## 验收标准

1. 公开夹具可确定性完成包含 DETECTED、NOT_DETECTED、INCONCLUSIVE 样本的有效试验，以及空白污染导致的 INVALIDATED 试验；重复执行的事件、曲线结果、原因和证据 SHA-256 完全一致。
2. 改变 JSON 批次大小、文件顺序和至少 20 个并发客户端的提交次序，不改变有效读数集合；完全重复只保留一条有效值，同键异值全部冲突，布局外孔位和缺失循环得到稳定错误。
3. 公开解析曲线逐项验证基线中位数、连续越阈、阈值相等、相邻点插值、早期越阈和缺点曲线；阈值循环在规定精度内与手算值一致。
4. 公开标准梯度验证固定精度回归、斜率及拟合度边界；空白、阳性、抑制和三重复孔组合均按规定优先级生成唯一结论与稳定原因顺序。
5. 并发分析只能产生一个活动任务；幂等重试返回同一任务，过期版本稳定失败。屏障测试固定取消先提交与结果先提交两种次序，并断言只有胜方状态可见。
6. 在批次归并、结果发布和证据封存事务点注入故障，均观察不到半成品；假时钟与持久化数据库可验证续租、过期回收、最大尝试和重启后结果等价。
7. 真实工作台必须通过后端接口完成冻结、读数上传、分析轮询、结果检查和证据下载；go test ./...、go build ./cmd/server、npm ci && npm run build 均可执行。
8. 生产代码不少于 20 个 Go 文件和 2000 行有效代码，目标约 27 文件、2520 行并保持在 2000—3000 行；至少 6 个有意义包。公开测试不少于 6 个文件、18 个具名测试；纯 Go SQLite 与 Dockerfile 支持 linux/amd64、linux/arm64 构建。

## 确定性测试场景

1. publictests/e2e_flow_test.go：TestValidMixedSampleCalls 验证同一有效试验中的三类样本结论及封存。
2. publictests/e2e_flow_test.go：TestBlankContaminationInvalidatesRun 验证空白污染压制全部样本结论。
3. publictests/e2e_flow_test.go：TestReplayProducesIdenticalEvidence 验证重启后历史重放哈希一致。
4. publictests/ingest_test.go：TestBatchAndArrivalOrderIndependence 以不同批次及并发顺序提交相同读数。
5. publictests/ingest_test.go：TestDuplicateAndConflictingReading 验证完全重复计数及同键异值全部隔离。
6. publictests/ingest_test.go：TestUnknownWellPrecisionAndMissingCycle 验证布局、精度和曲线完整性边界。
7. publictests/curve_test.go：TestBaselineMedianAndCrossingInterpolation 对照手算曲线检查量化结果。
8. publictests/curve_test.go：TestExactThresholdCountsAsCrossing 验证阈值相等的包含性。
9. publictests/curve_test.go：TestConsecutiveConfirmationRejectsSpike 验证单循环尖峰不构成越阈。
10. publictests/curve_test.go：TestEarlyCrossingAndConflictedPointInvalid 验证两类孔级缺陷。
11. publictests/quality_test.go：TestStandardCurveRegressionBoundaries 验证斜率、截距和拟合度边界。
12. publictests/quality_test.go：TestPositiveControlClosedInterval 验证阳性阈值循环闭区间。
13. publictests/quality_test.go：TestInhibitionAtLimitPasses 验证抑制差值恰等于上限。
14. publictests/quality_test.go：TestReplicateConsensusOutcomes 验证重复孔的检出、未检出及不确定组合。
15. publictests/quality_test.go：TestStableMultipleReasonOrdering 验证多缺陷原因优先级。
16. publictests/concurrency_test.go：TestSingleActiveAnalysisAndStaleVersion 验证唯一任务与乐观版本。
17. publictests/concurrency_test.go：TestCancelResultRaceBothOrders 使用屏障验证竞争双方顺序。
18. publictests/recovery_test.go：TestExpiredLeaseRecoveryMatchesCleanRun 验证假时钟重启恢复。
19. publictests/recovery_test.go：TestAtomicFailureInjection 验证接入、发布和封存故障均无半成品。

## 组件追踪关系

1. 组件 1 对应 internal/assay 的 model.go、validation.go、service.go、http.go，约 380 行；覆盖修订冻结、孔位约束、版本和幂等行为，由 e2e_flow_test.go 与 concurrency_test.go 验证。
2. 组件 2 对应 internal/ingest 的 reading.go、normalize.go、merge.go、http.go，约 390 行；覆盖读数归并、冲突和接入统计，由 ingest_test.go 验证。
3. 组件 3 对应 internal/curve 的 fixed.go、baseline.go、crossing.go、quantify.go，约 360 行；覆盖基线、连续越阈和插值，由 curve_test.go 验证。
4. 组件 4 对应 internal/adjudicate 的 regression.go、controls.go、consensus.go、decision.go，约 410 行；覆盖标准梯度、对照及样本结论，由 quality_test.go 验证。
5. 组件 5 对应 internal/workflow 的 states.go、jobs.go、worker.go、recovery.go，约 400 行；覆盖唯一任务、取消、租约及重启恢复，由 concurrency_test.go 与 recovery_test.go 验证。
6. 组件 6 对应 internal/evidence 的 database.go、migrate.go、repository.go、manifest.go、replay.go，约 440 行；覆盖 SQLite 事务、规范证据和重放，由 recovery_test.go 与 e2e_flow_test.go 验证。
7. cmd/server/main.go 与 bootstrap.go 约 140 行，负责配置、迁移、工作池、HTTP 路由和嵌入前端；总计 27 个生产 Go 文件、约 2520 行，测试、前端、生成文件、注释及空行不计入有效生产行数。

## 独特性

项目以水体样本的冻结孔位语义为基础，将逐循环荧光曲线、标准梯度质量、污染控制、扩增抑制和重复孔共识合并为可重放的靶标检测试验证据；其确定性越阈插值、全局与样本级质控分层以及历史证据哈希构成核心辨识度。
