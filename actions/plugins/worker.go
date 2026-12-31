package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
)

const (
	maxWorkerInputBytes  = 512 << 10
	maxWorkerOutputBytes = 512 << 10
	defaultWorkerTimeout = 3 * time.Second
)

type WorkerInvocation struct {
	requireNamedHandler bool
	RequestID           string         `json:"requestId"`
	PluginID            string         `json:"pluginId"`
	Handler             string         `json:"handler"`
	Destination         string         `json:"destination"`
	GrantedCapabilities []string       `json:"grantedCapabilities"`
	Input               map[string]any `json:"input"`
}

type WorkerResult struct {
	OK          bool           `json:"ok"`
	Output      map[string]any `json:"output,omitempty"`
	Diagnostics []string       `json:"diagnostics,omitempty"`
	Error       string         `json:"error,omitempty"`
}

// InvokeWorker executes a compiled JS/TS ESM handler inside an isolated Node.js child process.
// The child receives a stripped environment (no DB credentials, APP_KEY, or host secrets) and a strict timeout.
func InvokeWorker(
	ctx context.Context,
	plugin models.InstalledPlugin,
	artifactRoot string,
	entryRelPath string,
	requiredCapability string,
	inv WorkerInvocation,
	timeout time.Duration,
) (WorkerResult, error) {
	if !plugin.Enabled || !plugin.ServerWorkerEnabled {
		return WorkerResult{}, ErrWorkerDisabled
	}
	if requiredCapability != "" && !slices.Contains(plugin.ApprovedCapabilities, requiredCapability) {
		return WorkerResult{}, models.ErrForbidden
	}
	if err := validateEntryPath(entryRelPath, artifactRoot); err != nil {
		return WorkerResult{}, fmt.Errorf("%w: %v", models.ErrInvalid, err)
	}
	if timeout <= 0 || timeout > 10*time.Second {
		timeout = defaultWorkerTimeout
	}

	// Host always binds authoritative identity and approved capabilities.
	inv.PluginID = plugin.ID
	inv.GrantedCapabilities = slices.Clone(plugin.ApprovedCapabilities)
	payloadBytes, err := json.Marshal(inv)
	if err != nil {
		return WorkerResult{}, err
	}
	if len(payloadBytes) > maxWorkerInputBytes {
		return WorkerResult{}, fmt.Errorf("%w: worker input exceeds size limit", models.ErrInvalid)
	}

	absEntry, err := filepath.Abs(filepath.Join(artifactRoot, filepath.Clean(entryRelPath)))
	if err != nil {
		return WorkerResult{}, err
	}

	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Isolated runner script executes the exported handler on stdin JSON and prints one JSON result.
	const runner = `
import { pathToFileURL } from "node:url";
const entry = process.argv[1];
const chunks = [];
for await (const chunk of process.stdin) chunks.push(chunk);
const envelope = JSON.parse(Buffer.concat(chunks).toString("utf8"));
const mod = await import(pathToFileURL(entry).href);
const fn = mod[envelope.handler] ?? (process.argv[2] === "named" ? undefined : mod.default);
if (typeof fn !== "function") {
  process.stdout.write(JSON.stringify({ ok: false, error: "undeclared handler: " + envelope.handler }));
  process.exit(0);
}
const res = await fn(envelope);
process.stdout.write(JSON.stringify(res));
`
	cmd := exec.CommandContext(runCtx, "node", "--input-type=module", "-e", runner, absEntry)
	if inv.requireNamedHandler {
		cmd.Args = append(cmd.Args, "named")
	}
	// Strip environment variables so host secrets, DB credentials, and tokens are never inherited (J05, H4).
	safePath := os.Getenv("PATH")
	cmd.Env = []string{
		"PATH=" + safePath,
		"NODE_ENV=production",
		"HALO_PLUGIN_ID=" + plugin.ID,
		"HALO_DESTINATION=" + inv.Destination,
	}
	cmd.Stdin = bytes.NewReader(payloadBytes)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &limitedBuffer{buf: &stdout, max: maxWorkerOutputBytes}
	cmd.Stderr = &limitedBuffer{buf: &stderr, max: 16 << 10}

	err = cmd.Run()
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return WorkerResult{}, fmt.Errorf("plugin worker %q exceeded deadline (%s)", plugin.ID, timeout)
	}
	if err != nil {
		return WorkerResult{}, fmt.Errorf("plugin worker %q failed: %s", plugin.ID, strings.TrimSpace(stderr.String()))
	}
	var res WorkerResult
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &res); err != nil {
		return WorkerResult{}, fmt.Errorf("plugin worker %q returned malformed response", plugin.ID)
	}
	return res, nil
}

type limitedBuffer struct {
	buf *bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > l.max {
		return 0, errors.New("worker output exceeded maximum limit")
	}
	return l.buf.Write(p)
}
