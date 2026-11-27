package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"ncc/internal/proto"
)

const sendTimeout = 8 * time.Second

// Send delivers one sample. The panel answers 204 on success.
func Send(ctx context.Context, client *http.Client, cfg Config, s proto.Sample) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.PanelURL+"/api/v1/metrics", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil
	case http.StatusUnauthorized:
		return errors.New("código recusado pelo painel")
	default:
		return fmt.Errorf("o painel respondeu %s", resp.Status)
	}
}

// changeLog writes only when the situation changes, to spare the journal.
type changeLog struct {
	last string
	logf func(string, ...any)
}

func (c *changeLog) set(problem, failure, recovery string) {
	if problem == c.last {
		return
	}
	c.last = problem
	if problem == "" {
		c.logf("%s", recovery)
		return
	}
	c.logf("%s: %s", failure, problem)
}

// rootCause drops the request details, which change from attempt to attempt
// (local ports, for example).
func rootCause(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}

// Run collects and sends until ctx ends. A sample that cannot be delivered is
// discarded.
func Run(ctx context.Context, cfg Config, collect func(context.Context) (proto.Sample, []error),
	interval time.Duration, logf func(string, ...any)) error {
	client := &http.Client{
		Timeout:       sendTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	sending := &changeLog{logf: logf}
	collecting := &changeLog{logf: logf}

	collect(ctx) // reference reading for the CPU and network rates
	timer := time.NewTimer(min(time.Second, interval))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		sample, errs := collect(ctx)
		messages := make([]string, len(errs))
		for i, err := range errs {
			messages[i] = err.Error()
		}
		collecting.set(strings.Join(messages, "; "), "falha na coleta", "coleta restabelecida")

		err := Send(ctx, client, cfg, sample)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		problem := ""
		if err != nil {
			problem = rootCause(err)
		}
		sending.set(problem, "falha ao enviar", "envio restabelecido")

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
