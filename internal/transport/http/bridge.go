package httptransport

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-golpher/golpher"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/engine"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

type ctxKey string

const (
	ctxKeyRunID    ctxKey = "pd_run_id"
	ctxKeyProvider ctxKey = "pd_provider"
)

func runIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRunID).(string); ok {
		return domain.NormalizeRunID(v)
	}
	return domain.DefaultRunID
}

func withRunID(ctx context.Context, runID string) context.Context {
	return context.WithValue(ctx, ctxKeyRunID, domain.NormalizeRunID(runID))
}

func withProvider(ctx context.Context, provID string) context.Context {
	return context.WithValue(ctx, ctxKeyProvider, provID)
}

func buildWireRequest(req *golpher.Request, route provider.RouteBinding) *provider.WireRequest {
	raw := req.Raw()
	body, _ := req.Body()

	params := extractParams(route.Pattern, req)

	var form url.Values
	ct := strings.ToLower(raw.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/x-www-form-urlencoded") && len(body) > 0 {
		form, _ = url.ParseQuery(string(body))
	}

	return &provider.WireRequest{
		Method:  raw.Method,
		Path:    raw.URL.Path,
		Params:  params,
		Query:   raw.URL.Query(),
		Headers: raw.Header.Clone(),
		Body:    body,
		Form:    form,
	}
}

func extractParams(pattern string, req *golpher.Request) map[string]string {
	segments := strings.Split(strings.Trim(pattern, "/"), "/")
	var params map[string]string
	for _, seg := range segments {
		if strings.HasPrefix(seg, ":") || strings.HasPrefix(seg, "*") {
			name := seg[1:]
			if params == nil {
				params = make(map[string]string)
			}
			params[name] = req.Param(name)
		}
	}
	return params
}

func writeWireResponse(res *golpher.Response, wr *provider.WireResponse) error {
	if wr == nil {
		res.SetStatus(http.StatusOK)
		return nil
	}
	for k, v := range wr.Headers {
		res.Header().Set(k, v)
	}
	if wr.Status > 0 {
		res.SetStatus(wr.Status)
	}
	if len(wr.Body) == 0 {
		res.Raw().WriteHeader(res.Status())
		return nil
	}
	if wr.ContentType == "application/json" {
		return res.JSONBytes(wr.Body)
	}
	if wr.ContentType != "" {
		res.Header().Set("Content-Type", wr.ContentType)
	}
	return res.Send(wr.Body)
}

// applyChaos executes transport-level physical chaos actions via net/http ResponseController.
// When it hijacks and closes the socket, handled=true is returned so the caller stops immediately
// and returns nil to Golpher (preventing reportError writes on a closed connection).
func applyChaos(res *golpher.Response, action chaos.Action) (handled bool, err error) {
	switch action.Type {
	case chaos.ActionNone:
		return false, nil
	case chaos.ActionDropConnection, chaos.ActionPostDropConnection:
		rc := http.NewResponseController(res.Raw())
		conn, _, hijackErr := rc.Hijack()
		if hijackErr != nil {
			// Fallback when running under non-hijackable writers (e.g. ResponseRecorder).
			res.SetStatus(http.StatusBadGateway)
			res.Raw().WriteHeader(http.StatusBadGateway)
			return true, nil
		}
		_ = conn.Close()
		return true, nil
	case chaos.ActionDelayThenContinue:
		if action.Delay > 0 {
			time.Sleep(action.Delay)
		}
		return false, nil
	case chaos.ActionDelayThenStatus:
		if action.Delay > 0 {
			time.Sleep(action.Delay)
		}
		for k, v := range action.Headers {
			res.Header().Set(k, v)
		}
		status := action.HTTPStatus
		if status == 0 {
			status = http.StatusGatewayTimeout
		}
		res.SetStatus(status)
		res.Raw().WriteHeader(status)
		return true, nil
	case chaos.ActionHTTPStatus:
		for k, v := range action.Headers {
			res.Header().Set(k, v)
		}
		status := action.HTTPStatus
		if status == 0 {
			status = http.StatusInternalServerError
		}
		res.SetStatus(status)
		res.Raw().WriteHeader(status)
		return true, nil
	default:
		return false, nil
	}
}

func makeAuthMiddleware(p provider.Provider, eng *engine.Engine) golpher.MiddlewareFunc {
	spec := p.AuthSpec()
	return func(next golpher.HandlerFunc) golpher.HandlerFunc {
		return func(req *golpher.Request, res *golpher.Response) error {
			ctx := req.Context()
			runID := runIDFromContext(ctx)
			raw := req.Raw()

			switch spec.Kind {
			case provider.AuthNone:
				return next(req, res)
			case provider.AuthBearerStore:
				authHeader := raw.Header.Get("Authorization")
				if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
					return writeWireResponse(res, p.EncodeError(domain.Unauthorized("Missing or invalid token")))
				}
				token := strings.TrimSpace(authHeader[7:])
				valid, err := eng.ValidateOAuthToken(ctx, runID, p.ID(), token)
				if err != nil || !valid {
					return writeWireResponse(res, p.EncodeError(domain.Unauthorized("Invalid or expired token")))
				}
				return next(req, res)
			case provider.AuthBearerAny:
				authHeader := raw.Header.Get("Authorization")
				if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
					return writeWireResponse(res, p.EncodeError(domain.Unauthorized("Missing or invalid token")))
				}
				return next(req, res)
			case provider.AuthHeadersAutoProvision:
				vals := make([]string, len(spec.RequiredHeaders))
				for i, h := range spec.RequiredHeaders {
					v := strings.TrimSpace(raw.Header.Get(h))
					if v == "" {
						return writeWireResponse(res, p.EncodeError(domain.Unauthorized("Missing required auth header: "+h)))
					}
					vals[i] = v
				}
				if len(vals) >= 2 {
					ok, _ := eng.ValidateCredential(ctx, runID, p.ID(), vals[0], vals[1])
					if !ok {
						_ = eng.EnsureCredential(ctx, runID, p.ID(), vals[0], vals[1])
					}
				}
				return next(req, res)
			default:
				return next(req, res)
			}
		}
	}
}

func makeOperationHandler(p provider.Provider, route provider.RouteBinding, eng *engine.Engine) golpher.HandlerFunc {
	return func(req *golpher.Request, res *golpher.Response) error {
		ctx := withProvider(req.Context(), p.ID())
		req.SetContext(ctx)
		runID := runIDFromContext(ctx)
		wireReq := buildWireRequest(req, route)

		var (
			wireResp *provider.WireResponse
			err      error
		)

		switch route.Operation {
		case provider.OpOAuthToken:
			op, ok := p.(provider.OAuthProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("oauth not supported")))
			}
			in, decErr := op.DecodeOAuthRequest(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			tok, runErr := eng.IssueOAuthToken(ctx, runID, p.ID(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeOAuthResponse(tok)

		case provider.OpAuthorize:
			op, ok := p.(provider.Authorizer)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("authorize not supported")))
			}
			in, decErr := op.DecodeAuthorize(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			authRes, chaosRes, runErr := eng.Authorize(ctx, runID, p.ID(), p.Policy(), in)
			if handled, cErr := applyChaos(res, chaosRes.PreAction); handled {
				return cErr
			}
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			if handled, cErr := applyChaos(res, chaosRes.PostAction); handled {
				return cErr
			}
			entry := p.GSM().Resolve(authRes.Scenario, authRes.Amount, authRes.Cents, authRes.Captured)
			wireResp, err = op.EncodeAuthorize(authRes, entry)

		case provider.OpLookup:
			op, ok := p.(provider.LookupProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("lookup not supported")))
			}
			in, decErr := op.DecodeLookup(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			pay, runErr := eng.Lookup(ctx, runID, p.ID(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeLookup(pay, p.GSM())

		case provider.OpCapture:
			op, ok := p.(provider.Capturer)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("capture not supported")))
			}
			in, decErr := op.DecodeCapture(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			capRes, runErr := eng.Capture(ctx, runID, p.ID(), p.Policy(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeCapture(capRes)

		case provider.OpRefund:
			op, ok := p.(provider.Refunder)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("refund not supported")))
			}
			in, decErr := op.DecodeRefund(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			rfRes, runErr := eng.Refund(ctx, runID, p.ID(), p.Policy(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeRefund(rfRes)

		case provider.OpListRefunds:
			op, ok := p.(provider.RefundLister)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("list refunds not supported")))
			}
			payID, decErr := op.DecodeListRefunds(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			refunds, runErr := eng.ListRefunds(ctx, runID, p.ID(), payID)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeListRefunds(refunds)

		case provider.OpGetCharge:
			op, ok := p.(provider.ChargeProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("charges not supported")))
			}
			chID, decErr := op.DecodeGetCharge(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			ch, runErr := eng.GetCharge(ctx, runID, p.ID(), chID)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeCharge(ch, p.GSM())

		case provider.OpCaptureCharge:
			op, ok := p.(provider.ChargeProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("charges not supported")))
			}
			in, decErr := op.DecodeCaptureCharge(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			ch, runErr := eng.CaptureCharge(ctx, runID, p.ID(), p.Policy(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeCharge(ch, p.GSM())

		case provider.OpCancelCharge:
			op, ok := p.(provider.ChargeProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("charges not supported")))
			}
			in, decErr := op.DecodeCancelCharge(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			ch, runErr := eng.CancelCharge(ctx, runID, p.ID(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeCharge(ch, p.GSM())

		case provider.OpTokenize:
			op, ok := p.(provider.Tokenizer)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("tokenize not supported")))
			}
			in, decErr := op.DecodeTokenize(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			tokRes, runErr := eng.TokenizeCard(ctx, runID, p.ID(), in)
			if runErr != nil {
				return writeWireResponse(res, p.EncodeError(runErr))
			}
			wireResp, err = op.EncodeTokenize(tokRes)

		case provider.OpZeroAuth:
			op, ok := p.(provider.ZeroAuther)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("zero auth not supported")))
			}
			in, decErr := op.DecodeZeroAuth(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			zaRes, chaosRes := eng.ZeroAuth(ctx, runID, p.ID(), in)
			if handled, cErr := applyChaos(res, chaosRes.PreAction); handled {
				return cErr
			}
			entry := p.GSM().Resolve(zaRes.Scenario, 0, zaRes.Cents, false)
			wireResp, err = op.EncodeZeroAuth(zaRes, entry)

		case provider.OpCardBin:
			op, ok := p.(provider.CardBinProvider)
			if !ok {
				return writeWireResponse(res, p.EncodeError(domain.UnsupportedOperation("card bin not supported")))
			}
			bin, decErr := op.DecodeCardBin(wireReq)
			if decErr != nil {
				return writeWireResponse(res, p.EncodeError(decErr))
			}
			info := eng.LookupCardBin(bin)
			wireResp, err = op.EncodeCardBin(info)

		default:
			err = domain.UnsupportedOperation("unknown operation: " + string(route.Operation))
		}

		if err != nil {
			return writeWireResponse(res, p.EncodeError(err))
		}
		return writeWireResponse(res, wireResp)
	}
}
