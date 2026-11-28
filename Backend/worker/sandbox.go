package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const maxGeneratorOutput = 1024 * 1024

type GawkerRunner struct {
	Binary  string
	Timeout time.Duration
}

type gawkerRequest struct {
	Mode      string `json:"mode"`
	JobID     string `json:"job_id"`
	Language  string `json:"language"`
	Code      string `json:"code"`
	Stdin     string `json:"stdin"`
	TimeoutMS int    `json:"timeout_ms"`
}

type gawkerResponse struct {
	JobID  string `json:"job_id"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Error  string `json:"error"`
}

type generatorInput struct {
	UserID  int64           `json:"user_id"`
	LevelID int             `json:"level_id"`
	Seed    int64           `json:"seed"`
	Config  json.RawMessage `json:"config"`
}

type generatorOutput struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

func (g *GawkerRunner) Run(ctx context.Context, job Job) (Result, error) {
	if g.Binary == "" {
		return Result{}, fmt.Errorf("gawker sandbox binary is not configured")
	}

	timeout := g.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	config := job.Config
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}
	input, err := json.Marshal(generatorInput{
		UserID:  job.GithubID,
		LevelID: job.LevelID,
		Seed:    job.Seed,
		Config:  config,
	})
	if err != nil {
		return Result{}, err
	}

	request, err := json.Marshal(gawkerRequest{
		Mode:      "generate",
		JobID:     strconv.FormatInt(job.AssignmentID, 10),
		Language:  job.Language,
		Code:      job.SourceCode,
		Stdin:     string(input),
		TimeoutMS: int(timeout / time.Millisecond),
	})
	if err != nil {
		return Result{}, err
	}

	cmd := exec.CommandContext(ctx, g.Binary)
	cmd.Stdin = bytes.NewReader(request)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Result{}, fmt.Errorf("gawker sandbox timed out: %w", ctx.Err())
		}
		return Result{}, fmt.Errorf("gawker sandbox failed: %w: %s", err, stderr.String())
	}

	var response gawkerResponse
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		return Result{}, fmt.Errorf("decode gawker response: %w", err)
	}
	if response.Error != "" {
		return Result{}, fmt.Errorf("gawker generator error: %s", response.Error)
	}

	var output generatorOutput
	if err := json.Unmarshal([]byte(strings.TrimSpace(response.Stdout)), &output); err != nil {
		return Result{}, fmt.Errorf("decode generator output: %w", err)
	}
	if strings.TrimSpace(output.Input) == "" || strings.TrimSpace(output.Output) == "" {
		return Result{}, fmt.Errorf("generator returned empty input or output")
	}
	if len(output.Input) > maxGeneratorOutput || len(output.Output) > maxGeneratorOutput {
		return Result{}, fmt.Errorf("generator output exceeds %d bytes", maxGeneratorOutput)
	}

	return Result{Input: output.Input, Output: output.Output}, nil
}
