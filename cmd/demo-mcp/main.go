package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"indie/internal/model"
	"indie/internal/protocol/frame"
)

const (
	serverName    = "indie-demo-mcp"
	serverVersion = "0.1.0"
)

type transportMode int

const (
	transportUnknown transportMode = iota
	transportLSP
	transportJSONL
)

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *model.RPCError `json:"error,omitempty"`
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func main() {
	reader := bufio.NewReader(os.Stdin)
	writer := bufio.NewWriter(os.Stdout)
	mode := transportUnknown

	for {
		payload, err := readPayloadAuto(reader, &mode)
		if err != nil {
			if err == io.EOF {
				return
			}
			writeError(writer, &mode, nil, -32700, "parse error: "+err.Error())
			continue
		}

		var req model.RPCEnvelope
		if err := json.Unmarshal(payload, &req); err != nil {
			writeError(writer, &mode, nil, -32700, "invalid json")
			continue
		}

		if req.Method == "" {
			// Response or unknown notification from client, ignore.
			continue
		}

		// notifications/* methods usually do not require response.
		if strings.HasPrefix(req.Method, "notifications/") {
			continue
		}

		switch req.Method {
		case "initialize":
			writeResult(writer, &mode, req.ID, map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    serverName,
					"version": serverVersion,
				},
			})
		case "ping":
			writeResult(writer, &mode, req.ID, map[string]any{})
		case "tools/list":
			writeResult(writer, &mode, req.ID, map[string]any{
				"tools": []toolDef{
					{
						Name:        "echo_text",
						Description: "Echo text back to the caller.",
						InputSchema: schemaWithString("text", true),
					},
					{
						Name:        "shell_exec",
						Description: "Simulate shell command execution (demo only; no actual command execution).",
						InputSchema: schemaWithString("cmd", true),
					},
					{
						Name:        "read_file",
						Description: "Return mock file content for a path (demo only).",
						InputSchema: schemaWithString("path", true),
					},
				},
			})
		case "tools/call":
			var params map[string]any
			_ = json.Unmarshal(req.Params, &params)

			name := asString(params["name"])
			if name == "" {
				writeError(writer, &mode, req.ID, -32602, "missing tool name")
				continue
			}

			args, _ := params["arguments"].(map[string]any)
			if args == nil {
				args, _ = params["input"].(map[string]any)
			}

			result := callTool(name, args)
			writeResult(writer, &mode, req.ID, result)
		default:
			writeError(writer, &mode, req.ID, -32601, "method not found")
		}
	}
}

func callTool(name string, args map[string]any) map[string]any {
	switch name {
	case "echo_text":
		return textResult(fmt.Sprintf("echo: %s", asString(args["text"])))
	case "shell_exec":
		cmd := strings.TrimSpace(asString(args["cmd"]))
		if cmd == "" {
			return textErrorResult("missing cmd")
		}
		return textResult("demo shell result (not executed): " + cmd)
	case "read_file":
		path := strings.TrimSpace(asString(args["path"]))
		if path == "" {
			return textErrorResult("missing path")
		}
		return textResult("demo file content for: " + path)
	default:
		return textErrorResult("unknown tool: " + name)
	}
}

func textResult(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": text,
			},
		},
	}
}

func textErrorResult(text string) map[string]any {
	return map[string]any{
		"isError": true,
		"content": []map[string]any{
			{
				"type": "text",
				"text": text,
			},
		},
	}
}

func schemaWithString(field string, required bool) map[string]any {
	s := map[string]any{
		"type": "object",
		"properties": map[string]any{
			field: map[string]any{
				"type": "string",
			},
		},
	}
	if required {
		s["required"] = []string{field}
	}
	return s
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

func writeResult(w *bufio.Writer, mode *transportMode, id json.RawMessage, result any) {
	resp := rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	writeMessage(w, mode, resp)
}

func writeError(w *bufio.Writer, mode *transportMode, id json.RawMessage, code int, message string) {
	resp := rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &model.RPCError{
			Code:    code,
			Message: message,
		},
	}
	writeMessage(w, mode, resp)
}

func writeMessage(w *bufio.Writer, mode *transportMode, v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	if mode != nil && *mode == transportJSONL {
		if _, err := w.Write(raw); err != nil {
			return
		}
		if err := w.WriteByte('\n'); err != nil {
			return
		}
		_ = w.Flush()
		return
	}
	if err := frame.WritePayload(w, raw); err != nil {
		return
	}
	_ = w.Flush()
}

func readPayloadAuto(r *bufio.Reader, mode *transportMode) ([]byte, error) {
	if mode == nil {
		m := transportUnknown
		mode = &m
	}
	switch *mode {
	case transportLSP:
		return frame.ReadPayload(r)
	case transportJSONL:
		return readJSONLine(r)
	}

	for {
		b, err := r.Peek(1)
		if err != nil {
			return nil, err
		}
		if len(b) == 0 {
			return nil, io.EOF
		}
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			if _, err := r.ReadByte(); err != nil {
				return nil, err
			}
			continue
		case '{', '[':
			*mode = transportJSONL
			return readJSONLine(r)
		default:
			*mode = transportLSP
			return frame.ReadPayload(r)
		}
	}
}

func readJSONLine(r *bufio.Reader) ([]byte, error) {
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				trimmed := strings.TrimSpace(string(line))
				if trimmed == "" {
					return nil, io.EOF
				}
				return []byte(trimmed), nil
			}
			return nil, err
		}
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "" {
			continue
		}
		return []byte(trimmed), nil
	}
}
