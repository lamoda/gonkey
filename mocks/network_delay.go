package mocks

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"time"
)

type replyDelay func() time.Duration

type globalReplyDelayKey struct{}

func waitForReply(ctx context.Context, duration time.Duration) bool {
	if duration > 0 {
		timer := time.NewTimer(duration)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
		}
	}
	return ctx.Err() == nil
}

type delayedReply struct {
	delay replyDelay
	reply *constantReply
}

func (s *delayedReply) HandleRequest(w http.ResponseWriter, r *http.Request) []error {
	if !waitForReply(r.Context(), s.delay()) {
		return nil
	}
	return s.reply.HandleRequest(w, r)
}

type chunkedReply struct {
	reply          *constantReply
	numberOfChunks int
	totalDuration  time.Duration
}

func (s *chunkedReply) HandleRequest(w http.ResponseWriter, r *http.Request) []error {
	if r.Context().Err() != nil {
		return nil
	}
	body := s.reply.replyBody
	headers := w.Header()
	s.reply.setHeaders(headers)
	if _, hasType := headers["Content-Type"]; !hasType && headers.Get("Content-Encoding") == "" && headers.Get("Transfer-Encoding") == "" {
		headers.Set("Content-Type", http.DetectContentType(body))
	}
	w.WriteHeader(s.reply.statusCode)
	if r.Method == http.MethodHead {
		return nil
	}
	controller := http.NewResponseController(w)
	if err := controller.Flush(); err != nil {
		if errors.Is(err, http.ErrNotSupported) {
			return []error{fmt.Errorf("chunkedDribbleDelay requires a flushing response writer: %w", err)}
		}
		return nil
	}

	interval := s.totalDuration / time.Duration(s.numberOfChunks)
	extraNanos := s.totalDuration % time.Duration(s.numberOfChunks)
	chunkSize := len(body) / s.numberOfChunks
	extraBytes := len(body) % s.numberOfChunks
	nextChunk := time.Now()
	for i := range s.numberOfChunks {
		nextChunk = nextChunk.Add(interval)
		if time.Duration(i) < extraNanos {
			nextChunk = nextChunk.Add(time.Nanosecond)
		}
		if !waitForReply(r.Context(), time.Until(nextChunk)) {
			return nil
		}
		size := chunkSize
		if i < extraBytes {
			size++
		}
		if _, err := w.Write(body[:size]); err != nil {
			return nil
		}
		if err := controller.Flush(); err != nil {
			return nil
		}
		body = body[size:]
	}
	return nil
}

func loadGlobalDelay(settings map[string]any) (replyDelay, error) {
	if err := validateMapKeys(settings, "fixedDelay", "delayDistribution"); err != nil {
		return nil, err
	}
	fixed, hasFixed := settings["fixedDelay"]
	distribution, hasDistribution := settings["delayDistribution"]
	if hasFixed && hasDistribution {
		return nil, fmt.Errorf("choose either fixedDelay or delayDistribution")
	}
	if hasFixed {
		return loadFixedDelay(fixed, "fixedDelay")
	}
	if hasDistribution {
		return loadDelayDistribution(distribution)
	}
	return nil, nil
}

func (l *Loader) loadDelayStrategy(path string, def map[string]any, random bool) (ReplyStrategy, error) {
	var delay replyDelay
	var err error
	if random {
		delay, err = loadDelayDistribution(def["delayDistribution"])
	} else {
		delay, err = loadFixedDelay(def["duration"], "duration")
	}
	if err != nil {
		return nil, fmt.Errorf("at path %s: %w", path, err)
	}
	reply, err := l.loadConstantStrategy(def, false)
	if err != nil {
		return nil, err
	}
	return &delayedReply{delay: delay, reply: reply}, nil
}

func (l *Loader) loadChunkedDelayStrategy(path string, def map[string]any) (ReplyStrategy, error) {
	duration, err := parseReplyDuration(def["totalDuration"], "totalDuration", time.Nanosecond)
	if err != nil {
		return nil, fmt.Errorf("at path %s: %w", path, err)
	}
	reply, err := l.loadConstantStrategy(def, false)
	if err != nil {
		return nil, err
	}
	if len(reply.replyBody) == 0 {
		return nil, fmt.Errorf("at path %s: `chunkedDribbleDelay` requires a nonempty `body`", path)
	}
	count, ok := toInt(def["numberOfChunks"])
	if !ok || count < 1 || count > len(reply.replyBody) {
		return nil, fmt.Errorf("at path %s: `numberOfChunks` must be a positive integer no greater than the body length in bytes", path)
	}
	return &chunkedReply{reply: reply, numberOfChunks: count, totalDuration: duration}, nil
}

func loadFixedDelay(value any, field string) (replyDelay, error) {
	duration, err := parseReplyDuration(value, field, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	return func() time.Duration { return duration }, nil
}

func parseReplyDuration(value any, field string, minimum time.Duration) (time.Duration, error) {
	raw, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("`%s` requires a duration string (e.g. 2s)", field)
	}
	duration, err := time.ParseDuration(raw)
	if err != nil || duration < minimum {
		return 0, fmt.Errorf("`%s` must be a Go duration of at least %s, got %q", field, minimum, raw)
	}
	return duration, nil
}

func loadDelayDistribution(raw any) (replyDelay, error) {
	distribution, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("`delayDistribution` requires a mapping")
	}
	switch distribution["type"] {
	case "uniform":
		return loadUniformDelay(distribution)
	case "lognormal":
		return loadLognormalDelay(distribution)
	default:
		return nil, fmt.Errorf("`delayDistribution.type` must be uniform or lognormal")
	}
}

func loadUniformDelay(distribution map[string]any) (replyDelay, error) {
	if err := validateMapKeys(distribution, "type", "lower", "upper"); err != nil {
		return nil, err
	}
	lower, err := parseReplyDuration(distribution["lower"], "lower", 0)
	if err != nil {
		return nil, err
	}
	upper, err := parseReplyDuration(distribution["upper"], "upper", lower)
	if err != nil {
		return nil, err
	}
	return func() time.Duration {
		return lower + time.Duration(rand.Uint64N(uint64(upper-lower)+1))
	}, nil
}

func loadLognormalDelay(distribution map[string]any) (replyDelay, error) {
	if err := validateMapKeys(distribution, "type", "median", "sigma", "maxValue"); err != nil {
		return nil, err
	}
	median, err := parseReplyDuration(distribution["median"], "median", time.Nanosecond)
	if err != nil {
		return nil, err
	}
	sigma, ok := distribution["sigma"].(float64)
	if !ok {
		integer, _ := toInt(distribution["sigma"])
		sigma = float64(integer)
	}
	if !(sigma > 0) || math.IsInf(sigma, 0) {
		return nil, fmt.Errorf("`sigma` must be a finite positive number")
	}
	maxValue := time.Duration(math.MaxInt64)
	maxOffset := math.Inf(1)
	if rawMax, exists := distribution["maxValue"]; exists {
		maxValue, err = parseReplyDuration(rawMax, "maxValue", median)
		if err != nil {
			return nil, err
		}
		maxOffset = math.Log(float64(maxValue) / float64(median))
	}
	return func() time.Duration {
		for {
			offset := rand.NormFloat64() * sigma
			if offset <= maxOffset {
				sample := float64(median) * math.Exp(offset)
				if sample >= float64(maxValue) {
					return maxValue
				}
				return time.Duration(sample)
			}
		}
	}, nil
}
