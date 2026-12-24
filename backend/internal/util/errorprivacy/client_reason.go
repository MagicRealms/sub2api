package errorprivacy

import (
	"context"
	"net/http"
	"regexp"
	"sync/atomic"
)

// ClientReason identifies a failure diagnosed by the gateway. The final
// writer renders its public message after routing and diagnostics are done.
type ClientReason string

const (
	RequestBodyEmpty            ClientReason = "request_body_empty"
	InvalidJSON                 ClientReason = "invalid_json"
	InvalidRequest              ClientReason = "invalid_request"
	ModelRequired               ClientReason = "model_required"
	InvalidStream               ClientReason = "invalid_stream"
	EndpointNotSupported        ClientReason = "endpoint_not_supported"
	VideoReadUnavailable        ClientReason = "video_read_unavailable"
	ToolsRequireResponses       ClientReason = "tools_require_responses"
	DuplicateToolCall           ClientReason = "duplicate_tool_call_id"
	AgentHistoryUnavailable     ClientReason = "agent_history_unavailable"
	InvalidToolContext          ClientReason = "invalid_tool_context"
	ContextTooLong              ClientReason = "context_length_exceeded"
	InvalidPreviousResponseID   ClientReason = "invalid_previous_response_id"
	PreviousResponseUnavailable ClientReason = "previous_response_not_found"
	ContinuationNotSupported    ClientReason = "continuation_not_supported"
	InvalidAPIKey               ClientReason = "INVALID_API_KEY"
	APIKeyRequired              ClientReason = "API_KEY_REQUIRED"
	APIKeyDisabled              ClientReason = "API_KEY_DISABLED"
	APIKeyExpired               ClientReason = "API_KEY_EXPIRED"
	APIKeyQuotaExhausted        ClientReason = "API_KEY_QUOTA_EXHAUSTED"
	UserInactive                ClientReason = "USER_INACTIVE"
	GroupNotAllowed             ClientReason = "GROUP_NOT_ALLOWED"
	GroupDisabled               ClientReason = "GROUP_DISABLED"
	GroupDeleted                ClientReason = "GROUP_DELETED"
	AccessDenied                ClientReason = "ACCESS_DENIED"
	SubscriptionNotFound        ClientReason = "SUBSCRIPTION_NOT_FOUND"
	SubscriptionInvalid         ClientReason = "SUBSCRIPTION_INVALID"
	UsageLimitExceeded          ClientReason = "USAGE_LIMIT_EXCEEDED"
	KeyWindowLimit              ClientReason = "api_key_window_limit"
	InsufficientBalance         ClientReason = "INSUFFICIENT_BALANCE"
	ImageGenerationNotAllowed   ClientReason = "image_generation_not_allowed"
	ModelNotFound               ClientReason = "model_not_found"
	ContentPolicy               ClientReason = "content_policy"
	RateLimited                 ClientReason = "rate_limit_exceeded"
	QueueFull                   ClientReason = "gateway_queue_full"
	ConcurrencyLimited          ClientReason = "gateway_concurrency_limit"
	LargeRequestParseFailed     ClientReason = "large_request_parse_failed"
	RequestTooLarge             ClientReason = "request_too_large"
	ModelPricingUnavailable     ClientReason = "model_pricing_unavailable"
	BillingServiceUnavailable   ClientReason = "billing_service_error"
	APIKeyAuthOverloaded        ClientReason = "API_KEY_AUTH_OVERLOADED"
	NoAvailableRoute            ClientReason = "no_available_route"
	ServiceBusy                 ClientReason = "service_busy"
	ServiceAccessFailed         ClientReason = "service_access_failed"
	ServiceConnectionFailed     ClientReason = "service_connection_failed"
	InvalidModelResponse        ClientReason = "invalid_model_response"
	ModelResponseReadFailed     ClientReason = "model_response_read_failed"
	FirstOutputTimeout          ClientReason = "first_output_timeout"
	ServiceTimeout              ClientReason = "service_timeout"
	ModelServiceUnavailable     ClientReason = "model_service_unavailable"
	UpstreamStreamTruncated     ClientReason = "upstream_stream_truncated"
	UpstreamStreamReadError     ClientReason = "upstream_stream_read_error"
	UpstreamHTTP2StreamError    ClientReason = "upstream_http2_stream_error"
	InvalidAuthRateLimited      ClientReason = "INVALID_AUTH_RATE_LIMITED"
	APIKeyInQueryDeprecated     ClientReason = "api_key_in_query_deprecated"
)

type publicErrorDetails struct {
	message string
	param   string
}

var publicErrors = map[ClientReason]publicErrorDetails{
	RequestBodyEmpty:            {message: "请求体为空。请发送包含请求参数的 JSON。"},
	InvalidJSON:                 {message: "请求体格式错误。请检查 JSON 语法并使用 UTF-8 编码。"},
	InvalidRequest:              {message: "请求参数有误。请检查模型、输入内容和参数后重新发送。"},
	ModelRequired:               {message: "缺少有效的模型名称。请填写 model 字段或重新选择模型。", param: "model"},
	InvalidStream:               {message: "stream 字段格式错误。请使用 true 或 false。", param: "stream"},
	EndpointNotSupported:        {message: "当前 Key 的分组或模型不支持此接口。请更换分组、模型或使用支持的接口。"},
	VideoReadUnavailable:        {message: "当前模型服务不支持视频读取。请切换到支持视频读取的模型或分组。"},
	ToolsRequireResponses:       {message: "所选路由不支持当前工具。请通过 /v1/responses 使用支持这些工具的分组。"},
	DuplicateToolCall:           {message: "工具调用 ID 重复，请保留对话，核对结果后继续。", param: "input"},
	AgentHistoryUnavailable:     {message: "当前线路无法读取部分历史协作消息。请保留对话，补充任务目标和已完成的步骤，或联系管理员恢复原线路。", param: "input"},
	InvalidToolContext:          {message: "工具结果缺少对应的调用。请检查 call_id 和对应的 item_reference，或开启新对话。"},
	ContextTooLong:              {message: "对话内容过长。请缩短输入、压缩对话或开启新对话。 (context_length_exceeded: prompt is too long)"},
	InvalidPreviousResponseID:   {message: "previous_response_id 格式错误。请使用形如 resp_* 的响应 ID。", param: "previous_response_id"},
	PreviousResponseUnavailable: {message: "无法继续上一次响应。请开启新对话或重新发送完整上下文。 (previous_response_id not found)", param: "previous_response_id"},
	ContinuationNotSupported:    {message: "当前路由不支持通过 previous_response_id 续接。请重新发送完整上下文或更换分组。", param: "previous_response_id"},
	InvalidAPIKey:               {message: "API Key 无效。请检查客户端配置或更换本站签发的 Key。"},
	APIKeyRequired:              {message: "请求缺少 API Key。请在客户端配置 Key 或在请求头中发送。"},
	APIKeyDisabled:              {message: "此 API Key 已停用。请启用该 Key 或更换 Key。"},
	APIKeyExpired:               {message: "此 API Key 已过期。请更新有效期或更换 Key。"},
	APIKeyQuotaExhausted:        {message: "此 API Key 的额度已用完。请调整 Key 额度或更换 Key。"},
	UserInactive:                {message: "账号当前不可用。请联系本站客服。"},
	GroupNotAllowed:             {message: "此 API Key 当前无法使用所选分组。请在密钥管理中调整分组或更换 Key。"},
	GroupDisabled:               {message: "此 API Key 的分组已停用。请在密钥管理中更换分组。"},
	GroupDeleted:                {message: "此 API Key 的分组已删除。请在密钥管理中更换分组。"},
	AccessDenied:                {message: "当前网络地址不在此 API Key 的访问范围内。请检查 Key 的 IP 限制。"},
	SubscriptionNotFound:        {message: "当前分组没有有效订阅。请开通或续订此分组，或切换分组。"},
	SubscriptionInvalid:         {message: "此分组的订阅当前不可用。请查看订阅状态，或切换到可用分组。"},
	UsageLimitExceeded:          {message: "当前周期的使用额度已用完。请等待额度重置，或切换有额度的分组。"},
	KeyWindowLimit:              {message: "此 API Key 已用完当前周期的额度。请等待额度重置，或调整 Key 的周期额度。"},
	InsufficientBalance:         {message: "账户余额不足。请充值后重新发送，或切换到有可用额度的分组。"},
	ImageGenerationNotAllowed:   {message: "当前分组未开放生图。请选择支持生图的分组。"},
	ModelNotFound:               {message: "当前分组无法调用这个模型。请刷新模型列表并选择可用模型。"},
	ContentPolicy:               {message: "本次请求未通过内容检查。请调整输入后重试。 (request rejected by content policy)"},
	RateLimited:                 {message: "当前请求达到频率限制。请稍等后重试，或降低请求频率。"},
	QueueFull:                   {message: "等待处理的请求太多。请稍等后重试。"},
	ConcurrencyLimited:          {message: "同时进行的请求已达上限。请等待当前请求结束后重试。"},
	LargeRequestParseFailed:     {message: "请求解析失败，可能是对话上下文或附件过大。请压缩上下文、减少图片或工具输出，或新建对话后重试。"},
	RequestTooLarge:             {message: "请求内容过大。请缩短输入或减少附件后重试。"},
	ModelPricingUnavailable:     {message: "当前分组尚未配置此模型的价格。请更换模型或联系本站客服。"},
	BillingServiceUnavailable:   {message: "计费服务暂时不可用。请稍后重试。"},
	APIKeyAuthOverloaded:        {message: "密钥验证服务暂时不可用。请稍后重试。"},
	NoAvailableRoute:            {message: "当前分组暂时没有可用的模型服务。请稍后重试，或切换分组或模型。"},
	ServiceBusy:                 {message: "模型服务或网关当前繁忙。请稍等后重试。"},
	ServiceAccessFailed:         {message: "模型服务访问异常。请稍后重试，持续出现时请将请求 ID 发给本站客服。"},
	ServiceConnectionFailed:     {message: "本站暂时无法连接模型服务。请稍后重试，或切换模型。"},
	InvalidModelResponse:        {message: "模型服务没有返回可用的结果。请稍后重试，或切换模型。"},
	ModelResponseReadFailed:     {message: "本站未能完整读取模型结果。请稍后重试，或切换模型。"},
	FirstOutputTimeout:          {message: "模型服务在时限内未开始回复。请稍后重试，或换一个模型。"},
	ServiceTimeout:              {message: "请求处理超时。请稍后重试，或尝试缩短输入。"},
	ModelServiceUnavailable:     {message: "模型服务暂时无法完成请求。请稍后重试，或切换模型。"},
	UpstreamStreamTruncated:     {message: "模型回复在完成前中断。已收到的内容可能不完整，请稍后重新发送。"},
	UpstreamStreamReadError:     {message: "读取模型回复时连接异常。已收到的内容可能不完整，请稍后重新发送。"},
	UpstreamHTTP2StreamError:    {message: "传输模型回复时连接异常。已收到的内容可能不完整，请稍后重新发送。"},
	InvalidAuthRateLimited:      {message: "无效的密钥验证尝试过多。请检查客户端配置，稍等后重试。"},
	APIKeyInQueryDeprecated:     {message: "请在 Authorization 等请求头中发送 API Key，避免把密钥放在请求 URL 中。"},
}

type clientReasonMarkerKey struct{}

// ClientFailure carries the safe details for one final response.
type ClientFailure struct {
	reason       ClientReason
	model        string
	sizeLimit    int64
	routeMessage string
}

var publicModelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:-]{0,127}$`)

// ClientReasonMarker belongs to a single response or a single buffered route
// attempt. Ordered routing copies the reason only when it writes that attempt.
type ClientReasonMarker struct {
	value atomic.Pointer[ClientFailure]
}

func (m *ClientReasonMarker) Load() ClientFailure {
	if m != nil {
		if reason := m.value.Load(); reason != nil {
			return *reason
		}
	}
	return ClientFailure{}
}

func (m *ClientReasonMarker) CopyFrom(other *ClientReasonMarker) {
	if m != nil {
		reason := other.value.Load()
		if m.value.Load() != reason {
			m.value.Store(reason)
		}
	}
}

func WithClientReasonMarker(ctx context.Context, marker *ClientReasonMarker) context.Context {
	return context.WithValue(ctx, clientReasonMarkerKey{}, marker)
}

func ClientReasonMarkerFromContext(ctx context.Context) *ClientReasonMarker {
	marker, _ := ctx.Value(clientReasonMarkerKey{}).(*ClientReasonMarker)
	return marker
}

func MarkClientReason(ctx context.Context, reason ClientReason) {
	if _, known := publicErrors[reason]; known {
		markClientFailure(ctx, ClientFailure{reason: reason})
	}
}

func MarkRequestReason(req *http.Request, reason ClientReason) {
	if req != nil {
		MarkClientReason(req.Context(), reason)
	}
}

// MarkRouteMessage accepts administrator-defined routing text only. Keep it on
// this attempt so a discarded route cannot override the final public response.
func MarkRouteMessage(req *http.Request, reason ClientReason, message string) {
	if req == nil || (reason != NoAvailableRoute && reason != ServiceBusy) {
		MarkRequestReason(req, reason)
		return
	}
	normalized, err := NormalizeClientMessage(reason, message)
	if err != nil || normalized == "" {
		MarkRequestReason(req, reason)
		return
	}
	markClientFailure(req.Context(), ClientFailure{reason: reason, routeMessage: normalized})
}

func MarkModelNotFound(req *http.Request, model string) {
	if req != nil {
		// Only the customer-supplied model may be displayed. Addresses, keys
		// and private route identities are excluded even if supplied as a model.
		if len(model) > 128 || !publicModelName.MatchString(model) || identity.MatchString(model) || ScrubText(model) != model {
			model = ""
		}
		markClientFailure(req.Context(), ClientFailure{reason: ModelNotFound, model: model})
	}
}

func MarkRequestTooLarge(req *http.Request, limit int64) {
	if req != nil {
		markClientFailure(req.Context(), ClientFailure{reason: RequestTooLarge, sizeLimit: limit})
	}
}

func markClientFailure(ctx context.Context, failure ClientFailure) {
	if marker := ClientReasonMarkerFromContext(ctx); marker != nil {
		marker.value.Store(&failure)
	}
}
