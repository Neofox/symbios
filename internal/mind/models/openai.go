package models

import (
	"context"
	"errors"
	"fmt"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"

	"symbios/internal/mind"
	"symbios/internal/mind/budget"
)

// OpenAI asks OpenAI's models. This file is the only one that knows its
// library. No test and no CI run calls the real one.
type OpenAI struct {
	decisions openai.DecisionService
	responses responses.ResponseService
}

var (
	_ Judger = (*OpenAI)(nil)
	_ Writer = (*OpenAI)(nil)
)

// NewOpenAI returns a client with the operator's key. It never tries a
// request twice by itself: each one is paid for on its own. The library's usual
// client also takes an address, an organization and headers from the
// environment, which may be there for another tool. This one does not.
func NewOpenAI(key string, opts ...option.RequestOption) *OpenAI {
	opts = append([]option.RequestOption{option.WithEnvironmentProduction(), option.WithAPIKey(key), option.WithMaxRetries(0)}, opts...)
	return &OpenAI{openai.NewDecisionService(opts...), responses.NewResponseService(opts...)}
}

// Judge asks the Decisions API.
func (o *OpenAI) Judge(ctx context.Context, q JudgeRequest) (JudgeResult, error) {
	body := openai.DecisionNewParams{Model: q.Model, Input: openai.DecisionNewParamsInputUnion{OfString: param.NewOpt(q.Evidence)}}
	names := map[string]mind.Judge{}
	for i, j := range q.Questions {
		name := fmt.Sprintf("q%d", i+1)
		names[name] = j
		if len(j.Options) == 0 {
			body.Questions = append(body.Questions, openai.DecisionNewParamsQuestionUnion{OfPredicate: &openai.DecisionNewParamsQuestionPredicate{
				Name: param.NewOpt(name), Instructions: openai.DecisionNewParamsQuestionPredicateInstructionsUnion{OfString: param.NewOpt(j.Ask)}}})
			continue
		}
		choice := &openai.DecisionNewParamsQuestionChoice{Name: param.NewOpt(name), Instructions: openai.DecisionNewParamsQuestionChoiceInstructionsUnion{OfString: param.NewOpt(j.Ask)}}
		for _, option := range j.Options {
			choice.Choices = append(choice.Choices, openai.DecisionNewParamsQuestionChoiceChoice{Value: openai.DecisionNewParamsQuestionChoiceChoiceValueUnion{OfString: param.NewOpt(option)}})
		}
		body.Questions = append(body.Questions, openai.DecisionNewParamsQuestionUnion{OfChoice: choice})
	}
	res, err := o.decisions.New(ctx, body)
	if err != nil {
		return JudgeResult{}, plainError(err)
	}
	out := JudgeResult{Judged: map[string]mind.Judged{}}
	for _, a := range res.Answers {
		j, ok := names[a.Name]
		switch {
		case !ok:
		case a.Type == "predicate" && len(j.Options) == 0:
			out.Judged[j.Name] = mind.Judged{Permille: permille(a.Probability)}
		case a.Type == "choice" && len(j.Options) > 0:
			out.Judged[j.Name] = mind.Judged{Permille: permille(a.Confidence), Option: a.Choice.OfString}
		}
	}
	if u := res.Usage; res.JSON.Usage.Valid() {
		out.Usage = &budget.Usage{Input: u.InputTokens, Cached: u.InputTokensDetails.CachedTokens, CacheWrite: u.InputTokensDetails.CacheWriteTokens,
			Output: u.OutputTokens, Reasoning: u.OutputTokensDetails.ReasoningTokens}
	}
	return out, nil
}

// permille rounds a likelihood. What is none becomes -1 and is not used.
func permille(p float64) int {
	if !(p >= 0 && p <= 1) {
		return -1
	}
	return int(p*1000 + 0.5)
}

// Write asks the Responses API. It keeps nothing at the provider, and pays no
// more to be served first.
func (o *OpenAI) Write(ctx context.Context, q WriteRequest) (WriteResult, error) {
	res, err := o.responses.New(ctx, responses.ResponseNewParams{
		Model:           q.Model,
		Instructions:    param.NewOpt(q.Instructions),
		Input:           responses.ResponseNewParamsInputUnion{OfString: param.NewOpt(q.Input)},
		MaxOutputTokens: param.NewOpt(q.MaxOutput),
		Store:           param.NewOpt(false),
		ServiceTier:     responses.ResponseNewParamsServiceTierDefault,
		Reasoning:       shared.ReasoningParam{Effort: shared.ReasoningEffort(q.Effort)},
		Text: responses.ResponseTextConfigParam{Format: responses.ResponseFormatTextConfigUnionParam{
			OfJSONSchema: &responses.ResponseFormatTextJSONSchemaConfigParam{Name: q.SchemaName, Schema: q.Schema, Strict: param.NewOpt(true)}}},
	})
	if err != nil {
		return WriteResult{}, plainError(err)
	}
	out := WriteResult{Text: res.OutputText(), Cut: res.Status == responses.ResponseStatusIncomplete}
	for _, item := range res.Output {
		for _, part := range item.Content {
			out.Refused = out.Refused || part.Type == "refusal"
		}
	}
	if u := res.Usage; res.JSON.Usage.Valid() {
		out.Usage = &budget.Usage{Input: u.InputTokens, Cached: u.InputTokensDetails.CachedTokens, CacheWrite: u.InputTokensDetails.CacheWriteTokens,
			Output: u.OutputTokens, Reasoning: u.OutputTokensDetails.ReasoningTokens}
	}
	if !out.Cut && res.Status != responses.ResponseStatusCompleted {
		return WriteResult{Usage: out.Usage}, fmt.Errorf("models: a response that is %q", res.Status)
	}
	return out, nil
}

// usedUp are OpenAI's words for a limit or a balance that is used up.
// https://developers.openai.com/api/docs/guides/error-codes
var usedUp = map[string]bool{"api_key_spend_limit_exceeded": true, "project_spend_limit_exceeded": true, "organization_spend_limit_exceeded": true,
	"organization_usage_limit_exceeded": true, "credit_balance_exhausted": true, "insufficient_quota": true}

// plainError keeps what matters of a failure. The provider's own text can hold
// parts of the question, and the library's the key, so neither is passed on.
func plainError(err error) error {
	var api *openai.Error
	switch {
	case errors.As(err, &api) && api.StatusCode == 429:
		if usedUp[api.Code] {
			return ErrNoMoney
		}
		return ErrBusy
	case errors.As(err, &api) && api.StatusCode >= 400 && api.StatusCode < 500 && api.StatusCode != 408:
		return fmt.Errorf("%w: status %d", ErrTurnedAway, api.StatusCode)
	case errors.As(err, &api):
		return fmt.Errorf("models: the provider failed with status %d", api.StatusCode)
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	}
	return errors.New("models: the provider could not be reached, or did not finish")
}
