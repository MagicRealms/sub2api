# Responses 工具历史中的重复调用 ID

本规则适用于 Responses HTTP 请求和 WebSocket 的 `response.create`。同一工具可以多次运行。工具名、参数或结果相同都可以正常出现。一次调用和对应的结果本来就要共用同一个 `call_id`。

## 处理规则

以读取同一文件为例，客户端两次都用了 `call_x`。第一次返回旧内容，第二次返回新内容。网关保留第一次的 `call_x`，给第二次调用和新内容分配同一个新 ID。模型仍按顺序看到两个结果。

| 历史形态 | 处理 |
| --- | --- |
| 每次调用都有独立 ID | 原样转发 |
| 同一个 ID 的调用和结果先后配对完成，结果、参数或工具不同，或两次之间有其他历史项 | 保留各次执行，后续完整配对在转发副本中成对改号 |
| 相邻且相同的调用、结果，或整组连续重复，且能还原为完整配对 | 作为重传合并。两组逐项相同且没有轮次边界的记录无法区分，沿用原有的合并行为 |
| 调用和结果配对后，同一个 ID 又上报等价结果，期间没有这个 ID 的新调用 | 即便中间隔着消息或其他工具，也只合并多出的结果，原样保留首次结果和中间历史 |
| 同一 ID 有交错调用、多个不同结果找不到对应调用、调用未完成、类型不匹配或复用了独立的历史项 ID | 停止转发，保留 `duplicate_tool_call_id` 错误分类 |

同一 ID 的多份结果只与最近一次完成的执行比较。例如，读取文件返回 A，用户发了一条消息，又收到同一份 A，网关只保留第一份 A 和用户消息。如果后来重读文件得到 B，再收到一份没有新调用的 A，网关不会把它归到更早的读取记录里。

对 `function_call_output` 和 `custom_tool_call_output`，允许未被引用的结果项 ID 不同、补全与调用一致的工具名或 `completed` 状态，以及字符串和单个纯 `input_text` 块之间的等价表示。仅忽略顶层或 `metadata` 直属的字符串或数值型 `created_at`、`completed_at`、`timestamp`、`duration_ms`、`latency_ms`、`trace_id` 和 `request_id`。输出内同名字段、空白、附件、错误标志和未知字段的差异都必须保留。其他工具仍要求整个结果项相同。超出比较预算而无法确认等价时，保留冲突保护。

仅处理可以在本地明确配对的历史。与冲突无关的 `item_reference` 不会阻止处理。若冲突项本身被引用，或存在依赖外部的会话、父响应、持久化或后台任务状态，就不改写这些重复 ID。WebSocket 转 HTTP 时，如果本连接已完整还原父响应历史，会在拼接工具结果后重新检查发给上游的副本。

同一份输入的映射可重复生成。新 ID 会避开请求中已有的调用、历史项、引用及常见前缀别名。所有冲突检查通过后一次性生成转发副本。网关不会为修复工具历史额外请求模型、执行命令或伪造工具结果。

## 排查

- `openai.duplicate_tool_calls_remapped` 的 `pairs` 是改号的调用与结果对数。
- `openai.duplicate_tool_calls_removed` 的 `items` 是合并掉的历史项数。`separated_outputs` 统计与上一份同 ID 结果之间隔着其他项的重传，`equivalent_outputs` 统计原始字节不同但等价的结果。两项可能重叠。
- `openai.duplicate_tool_call_conflict` 的 `reason` 标明原因。例如 `overlapping_calls` 表示调用交错，`conflicting_outputs` 表示结果冲突，`missing_output` 表示缺少结果，`linked_reference` 表示存在关联引用，`external_history` 表示依赖外部状态。

结果冲突额外记录 `separated` 以及 `output_difference`。后者区分 `content`（正文或附件）、`status`（完成状态）、`tool_name`（工具名）、`tool_type`（工具类型）、`metadata`（其他字段）、`structured_result`（其他工具的结构化结果）和 `comparison_limit`（超过比较预算）。

这些日志记录处理动作，同一次请求可能包含多种动作。统计客户受影响次数时应按请求或会话核对最终状态。新增字段不记录调用 ID、参数和工具输出。遇到无法配对的结果，请先核对客户端最近的工具执行记录，尤其是写文件和运行命令等有副作用的操作。
