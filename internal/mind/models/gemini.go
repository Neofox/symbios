package models

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"google.golang.org/genai"
	"google.golang.org/genai/interactions"
	"google.golang.org/genai/interactions/models/apierrors"
	"google.golang.org/genai/interactions/models/decisions"
	ginteractions "google.golang.org/genai/interactions/models/interactions"
	"google.golang.org/genai/interactions/models/operations"
	"google.golang.org/genai/interactions/retry"

	"symbios/internal/mind"
	"symbios/internal/mind/budget"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

// Option configures NewGemini. Used by tests to point at a loopback server or
// intercept outgoing requests.
type Option func(*geminiConfig)

type geminiConfig struct {
	baseURL    string
	httpClient *http.Client
}

// WithBaseURL overrides the Gemini API base URL.
func WithBaseURL(baseURL string) Option {
	return func(c *geminiConfig) { c.baseURL = baseURL }
}

// WithHTTPClient overrides the HTTP client used for Gemini requests.
func WithHTTPClient(client *http.Client) Option {
	return func(c *geminiConfig) { c.httpClient = client }
}

// Gemini asks Google's Gemini models. This file is the only one that knows its
// library. No test and no CI run calls the real one.
type Gemini struct {
	decisions    *interactions.Decisions
	interactions *interactions.Interactions
	initErr      error
}

var (
	_ Judger = (*Gemini)(nil)
	_ Writer = (*Gemini)(nil)
)

var noRetries = retry.Config{Strategy: "none"}

// NewGemini returns a client with the operator's key. It never tries a request
// twice by itself: each one is paid for on its own. The library's usual client
// also reads keys, endpoints, API versions and Vertex settings from the
// environment, which may be there for another tool. This one does not.
func NewGemini(key string, opts ...Option) *Gemini {
	if strings.TrimSpace(key) == "" {
		return &Gemini{initErr: fmt.Errorf("%w: empty key", ErrTurnedAway)}
	}
	cfg := geminiConfig{baseURL: defaultGeminiBaseURL}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.baseURL == "" {
		cfg.baseURL = defaultGeminiBaseURL
	}
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:     key,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: cfg.httpClient,
		HTTPOptions: genai.HTTPOptions{
			BaseURL:    cfg.baseURL,
			APIVersion: "v1",
		},
	})
	if err != nil {
		return &Gemini{initErr: errors.New("models: the provider client could not be created")}
	}
	return &Gemini{decisions: client.Decisions, interactions: client.Interactions}
}

// Judge asks the Gemini Decisions API (v1beta).
func (g *Gemini) Judge(ctx context.Context, q JudgeRequest) (JudgeResult, error) {
	if g.initErr != nil {
		return JudgeResult{}, g.initErr
	}
	questions := make(map[string]decisions.Question, len(q.Questions))
	names := make(map[string]mind.Judge, len(q.Questions))
	for i, j := range q.Questions {
		name := fmt.Sprintf("q%d", i+1)
		names[name] = j
		if len(j.Options) == 0 {
			questions[name] = decisions.NewQuestion(decisions.NoulQuestion{
				Instructions: decisions.NewNoulQuestionInstructions(j.Ask),
			})
			continue
		}
		criteria := make(map[string]string, len(j.Options))
		for _, option := range j.Options {
			criteria[option] = ""
		}
		questions[name] = decisions.NewQuestion(decisions.ChoiceQuestion{
			Instructions: decisions.NewChoiceQuestionInstructions(j.Ask),
			Criteria:     criteria,
		})
	}
	apiVersion := "v1beta"
	res, err := g.decisions.Create(ctx, operations.CreateDecisionRequest{
		APIVersion: &apiVersion,
		Body: decisions.CreateDecisionRequest{
			Model:     q.Model,
			Input:     decisions.NewInput(q.Evidence),
			Questions: questions,
		},
	}, operations.WithRetries(noRetries))
	if err != nil {
		return JudgeResult{}, plainError(err)
	}
	body := res.GetCreateDecisionResponse()
	if body == nil {
		return JudgeResult{}, errors.New("models: the provider returned an empty decision")
	}
	out := JudgeResult{Judged: map[string]mind.Judged{}}
	for name, a := range body.Answers {
		j, ok := names[name]
		switch {
		case !ok:
		case a.Type == decisions.AnswerTypeNoul && a.NoulAnswer != nil && len(j.Options) == 0:
			out.Judged[j.Name] = mind.Judged{Permille: permille(a.NoulAnswer.Noul)}
		case a.Type == decisions.AnswerTypeChoice && a.ChoiceAnswer != nil && len(j.Options) > 0:
			out.Judged[j.Name] = mind.Judged{Permille: permille(a.ChoiceAnswer.Confidence), Option: a.ChoiceAnswer.Choice}
		}
	}
	out.Usage = toBudgetUsage(body.Usage)
	return out, nil
}

// permille rounds a likelihood. What is none becomes -1 and is not used.
func permille(p float64) int {
	if !(p >= 0 && p <= 1) {
		return -1
	}
	return int(p*1000 + 0.5)
}

// Write asks the Gemini Interactions API (v1). It keeps nothing at the
// provider, pays no more to be served first, and disables automatic SDK
// continuation hops so each request is billed at most once.
func (g *Gemini) Write(ctx context.Context, q WriteRequest) (WriteResult, error) {
	if g.initErr != nil {
		return WriteResult{}, g.initErr
	}
	store := false
	input := ginteractions.NewInteractionsInput(q.Input)
	rf := ginteractions.NewResponseFormat(ginteractions.TextResponseFormat{
		MimeType: ginteractions.TextResponseFormatMimeTypeApplicationJSON.ToPointer(),
		Schema:   q.Schema,
	})
	respFmt := ginteractions.NewCreateModelInteractionResponseFormat(rf)

	gen := &ginteractions.GenerationConfig{}
	if q.MaxOutput > 0 {
		maxOut := int(q.MaxOutput)
		gen.MaxOutputTokens = &maxOut
	}
	if q.Effort != "" {
		gen.ThinkingLevel = ginteractions.ThinkingLevel(q.Effort).ToPointer()
	}

	reqBody := ginteractions.CreateModelInteraction{
		Model:            ginteractions.Model(q.Model),
		Input:            &input,
		Store:            &store,
		ServiceTier:      ginteractions.ServiceTierStandard.ToPointer(),
		GenerationConfig: gen,
		ResponseFormat:   &respFmt,
	}
	if q.Instructions != "" {
		instructions := q.Instructions
		reqBody.SystemInstruction = &instructions
	}

	apiVersion := "v1"
	res, err := g.interactions.Create(ctx, operations.CreateInteractionRequest{
		APIVersion: &apiVersion,
		Body:       operations.NewCreateInteractionRequestBody(reqBody),
	}, operations.WithRetries(noRetries), operations.WithAutomaticContinuation(false))
	if err != nil {
		return WriteResult{}, plainError(err)
	}
	ix := res.GetInteraction()
	if ix == nil {
		return WriteResult{}, errors.New("models: the provider returned an empty interaction")
	}
	var text string
	if ix.OutputText != nil {
		text = *ix.OutputText
	}
	out := WriteResult{
		Text:    text,
		Refused: isRefusalInteraction(ix),
		Cut:     ix.Status == ginteractions.InteractionStatusIncomplete || ix.Status == ginteractions.InteractionStatusRequiresContinuation,
		Usage:   toBudgetUsage(ix.Usage),
	}
	if !out.Refused && !out.Cut && ix.Status != ginteractions.InteractionStatusCompleted {
		return WriteResult{Usage: out.Usage}, fmt.Errorf("models: a response that is %q", ix.Status)
	}
	return out, nil
}

// toBudgetUsage maps Gemini's Usage onto the ledger's Usage. Gemini bills
// output and thought tokens together at the output rate, and budget.Usage.sane
// requires Reasoning <= Output, so Output is total_output_tokens +
// total_thought_tokens and Reasoning is total_thought_tokens.
func toBudgetUsage(u *ginteractions.Usage) *budget.Usage {
	if u == nil {
		return nil
	}
	if u.TotalInputTokens == nil && u.TotalCachedTokens == nil && u.TotalOutputTokens == nil && u.TotalThoughtTokens == nil && u.TotalTokens == nil {
		return nil
	}
	input := int64(derefInt(u.TotalInputTokens))
	cached := int64(derefInt(u.TotalCachedTokens))
	outTokens := int64(derefInt(u.TotalOutputTokens))
	thought := int64(derefInt(u.TotalThoughtTokens))
	output := outTokens + thought
	if outTokens < 0 {
		output = outTokens
	}
	return &budget.Usage{
		Input:     input,
		Cached:    cached,
		Output:    output,
		Reasoning: thought,
	}
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func isRefusalInteraction(ix *ginteractions.Interaction) bool {
	for _, e := range ix.Errors {
		if looksLikeRefusal(derefStr(e.Code), derefStr(e.Message)) {
			return true
		}
	}
	for _, step := range ix.Steps {
		if step.ModelOutputStep != nil && step.ModelOutputStep.Error != nil {
			if looksLikeRefusal(derefStr(step.ModelOutputStep.Error.Message)) {
				return true
			}
		}
	}
	return false
}

func looksLikeRefusal(fields ...string) bool {
	for _, f := range fields {
		s := strings.ToLower(f)
		for _, needle := range []string{"safety", "prohibited", "recitation", "blocklist", "spii", "content_filter", "refusal"} {
			if strings.Contains(s, needle) {
				return true
			}
		}
	}
	return false
}

// usedUp are error codes/reasons indicating a quota, billing, or spend limit
// has been exhausted (distinct from transient rate limiting).
var usedUp = map[string]bool{
	"insufficient_quota":                true,
	"quota_exceeded":                    true,
	"free_tier_quota_exceeded":          true,
	"spending_limit_exceeded":           true,
	"api_key_spend_limit_exceeded":      true,
	"project_spend_limit_exceeded":      true,
	"organization_spend_limit_exceeded": true,
	"organization_usage_limit_exceeded": true,
	"credit_balance_exhausted":          true,
	"billing_not_active":                true,
	"billing_disabled":                  true,
	"budget_exceeded":                   true,
}

type googleErrorBody struct {
	Error struct {
		Code    any    `json:"code"`
		Status  string `json:"status"`
		Message string `json:"message"`
		Details []struct {
			Reason string `json:"reason"`
		} `json:"details"`
	} `json:"error"`
}

func isQuotaExhausted(code, msg, body string) bool {
	checkCode := func(c string) bool {
		return usedUp[strings.ToLower(strings.TrimSpace(c))]
	}
	checkMsg := func(m string) bool {
		s := strings.ToLower(m)
		for _, needle := range []string{
			"exceeded your current quota",
			"quota exceeded",
			"insufficient_quota",
			"spending limit",
			"spend_limit",
			"credit balance",
			"billing",
			"budget exceeded",
		} {
			if strings.Contains(s, needle) {
				return true
			}
		}
		return false
	}
	if checkCode(code) || checkMsg(code) || checkMsg(msg) {
		return true
	}
	if body != "" {
		var parsed googleErrorBody
		if err := json.Unmarshal([]byte(body), &parsed); err == nil {
			if s, ok := parsed.Error.Code.(string); ok && (checkCode(s) || checkMsg(s)) {
				return true
			}
			if checkCode(parsed.Error.Status) || checkMsg(parsed.Error.Message) {
				return true
			}
			for _, d := range parsed.Error.Details {
				if checkCode(d.Reason) || checkMsg(d.Reason) {
					return true
				}
			}
		}
	}
	return false
}

func extractAPIError(err error) (status int, code, msg, body string, ok bool) {
	var clientErr *apierrors.CreateInteractionClientError
	if errors.As(err, &clientErr) && clientErr.HTTPMeta.Response != nil {
		return clientErr.HTTPMeta.Response.StatusCode, derefStr(clientErr.Error_.Code), derefStr(clientErr.Error_.Message), "", true
	}
	var serverErr *apierrors.CreateInteractionServerError
	if errors.As(err, &serverErr) && serverErr.HTTPMeta.Response != nil {
		return serverErr.HTTPMeta.Response.StatusCode, derefStr(serverErr.Error_.Code), derefStr(serverErr.Error_.Message), "", true
	}
	var valErr *apierrors.ResponseValidationError
	if errors.As(err, &valErr) && valErr.StatusCode > 0 {
		return valErr.StatusCode, "", "", valErr.Body, true
	}
	var apiErr *apierrors.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode > 0 {
		return apiErr.StatusCode, "", "", apiErr.Body, true
	}
	return 0, "", "", "", false
}

// plainError keeps what matters of a failure. The provider's own text can hold
// parts of the question, and the library's the key, so neither is passed on.
func plainError(err error) error {
	if status, code, msg, body, ok := extractAPIError(err); ok {
		switch {
		case status == 429:
			if isQuotaExhausted(code, msg, body) {
				return ErrNoMoney
			}
			return ErrBusy
		case status >= 400 && status < 500 && status != 408:
			return fmt.Errorf("%w: status %d", ErrTurnedAway, status)
		default:
			return fmt.Errorf("models: the provider failed with status %d", status)
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	}
	return errors.New("models: the provider could not be reached, or did not finish")
}
