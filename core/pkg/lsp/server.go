package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"github.com/omardelahoz/fenix-ai-sdlc/core/pkg/parser"
)

// Server implements a Language Server Protocol (LSP) server for FDL, WDL, and PMF (SPEC-310 / Fase 5.3).
type Server struct {
	reader   *bufio.Reader
	writer   io.Writer
	writeMu  sync.Mutex
	docMu    sync.RWMutex
	docs     map[string]string
	shutdown bool
}

// NewServer creates an LSP server reading from in and writing to out (typically os.Stdin / os.Stdout).
func NewServer(in io.Reader, out io.Writer) *Server {
	return &Server{
		reader: bufio.NewReader(in),
		writer: out,
		docs:   make(map[string]string),
	}
}

// Run processes JSON-RPC messages until EOF, context cancellation, or LSP exit.
func (s *Server) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg, err := ReadMessage(s.reader)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if stop := s.handleMessage(msg); stop {
			return nil
		}
	}
}

func (s *Server) handleMessage(msg *RPCMessage) (shouldExit bool) {
	switch msg.Method {
	case "initialize":
		s.sendResult(msg.ID, map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync": 1, // Full document sync
				"hoverProvider":    true,
				"completionProvider": map[string]any{
					"triggerCharacters": []string{" ", ":"},
				},
			},
			"serverInfo": map[string]any{
				"name":    "fenix-lsp",
				"version": "0.1.0",
			},
		})

	case "initialized":
		// No response required for notification.

	case "shutdown":
		s.shutdown = true
		s.sendResult(msg.ID, nil)

	case "exit":
		return true

	case "textDocument/didOpen":
		var params struct {
			TextDocument struct {
				URI  string `json:"uri"`
				Text string `json:"text"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			s.setDoc(params.TextDocument.URI, params.TextDocument.Text)
			s.publishDiagnostics(params.TextDocument.URI, params.TextDocument.Text)
		}

	case "textDocument/didChange":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && len(params.ContentChanges) > 0 {
			text := params.ContentChanges[len(params.ContentChanges)-1].Text
			s.setDoc(params.TextDocument.URI, text)
			s.publishDiagnostics(params.TextDocument.URI, text)
		}

	case "textDocument/didSave":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Text *string `json:"text,omitempty"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			text := s.getDoc(params.TextDocument.URI)
			if params.Text != nil {
				text = *params.Text
				s.setDoc(params.TextDocument.URI, text)
			}
			s.publishDiagnostics(params.TextDocument.URI, text)
		}

	case "textDocument/didClose":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			s.deleteDoc(params.TextDocument.URI)
			s.sendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
				URI:         params.TextDocument.URI,
				Diagnostics: []Diagnostic{},
			})
		}

	case "textDocument/completion":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position Position `json:"position"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			s.sendResult(msg.ID, s.completionsForURI(params.TextDocument.URI))
		} else {
			s.sendResult(msg.ID, []CompletionItem{})
		}

	case "textDocument/hover":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
			Position Position `json:"position"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			text := s.getDoc(params.TextDocument.URI)
			word := wordAtPosition(text, params.Position)
			if doc, ok := keywordDocs[word]; ok {
				s.sendResult(msg.ID, Hover{
					Contents: MarkupContent{Kind: "markdown", Value: doc},
				})
				return false
			}
		}
		s.sendResult(msg.ID, nil)

	default:
		// Reply with nil for unhandled requests with an ID so clients never hang.
		if msg.ID != nil {
			s.sendResult(msg.ID, nil)
		}
	}
	return false
}

func (s *Server) publishDiagnostics(uri, text string) {
	filePath := uriToPath(uri)
	lang, err := parser.DetectLanguage(filePath)
	if err != nil {
		return
	}

	res := parser.ValidateSource(lang, text, filePath)
	diags := make([]Diagnostic, 0, len(res.Diagnostics))
	for _, d := range res.Diagnostics {
		line := d.Span.Start.Line - 1
		if line < 0 {
			line = 0
		}
		col := d.Span.Start.Column - 1
		if col < 0 {
			col = 0
		}
		endLine := d.Span.End.Line - 1
		if endLine < line {
			endLine = line
		}
		endCol := d.Span.End.Column - 1
		if endCol <= col {
			endCol = col + 1
		}

		sev := 1 // Error
		if d.Severity == parser.SeverityWarning {
			sev = 2 // Warning
		}

		diags = append(diags, Diagnostic{
			Range: Range{
				Start: Position{Line: line, Character: col},
				End:   Position{Line: endLine, Character: endCol},
			},
			Severity: sev,
			Source:   "fenix-" + strings.ToLower(string(lang)),
			Message:  d.Message,
		})
	}

	s.sendNotification("textDocument/publishDiagnostics", PublishDiagnosticsParams{
		URI:         uri,
		Diagnostics: diags,
	})
}

func (s *Server) completionsForURI(uri string) []CompletionItem {
	lang, err := parser.DetectLanguage(uriToPath(uri))
	if err != nil {
		return []CompletionItem{}
	}
	switch lang {
	case parser.LangFDL:
		return fdlCompletions
	case parser.LangWDL:
		return wdlCompletions
	case parser.LangPMF:
		return pmfCompletions
	default:
		return []CompletionItem{}
	}
}

func (s *Server) sendResult(id *json.RawMessage, result any) {
	if id == nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = WriteMessage(s.writer, RPCMessage{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func (s *Server) sendNotification(method string, params any) {
	raw, err := json.Marshal(params)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = WriteMessage(s.writer, RPCMessage{
		JSONRPC: "2.0",
		Method:  method,
		Params:  raw,
	})
}

func (s *Server) setDoc(uri, text string) {
	s.docMu.Lock()
	s.docs[uri] = text
	s.docMu.Unlock()
}

func (s *Server) getDoc(uri string) string {
	s.docMu.RLock()
	defer s.docMu.RUnlock()
	return s.docs[uri]
}

func (s *Server) deleteDoc(uri string) {
	s.docMu.Lock()
	delete(s.docs, uri)
	s.docMu.Unlock()
}

func uriToPath(uri string) string {
	if u, err := url.Parse(uri); err == nil && u.Scheme == "file" {
		return filepath.FromSlash(u.Path)
	}
	return uri
}

func wordAtPosition(text string, pos Position) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if pos.Line < 0 || pos.Line >= len(lines) {
		return ""
	}
	runes := []rune(lines[pos.Line])
	if pos.Character < 0 || pos.Character >= len(runes) {
		return ""
	}
	isWord := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
	}
	start := pos.Character
	for start > 0 && isWord(runes[start-1]) {
		start--
	}
	end := pos.Character
	for end < len(runes) && isWord(runes[end]) {
		end++
	}
	return string(runes[start:end])
}

var fdlCompletions = []CompletionItem{
	{Label: "product", Kind: 14, Detail: "FDL Root", Documentation: "Declares the product name at the top of an FDL file."},
	{Label: "vision", Kind: 14, Detail: "FDL Section", Documentation: "Describes the product's overarching vision and goals."},
	{Label: "users", Kind: 14, Detail: "FDL Section", Documentation: "Lists target user personas and their responsibilities."},
	{Label: "constraints", Kind: 14, Detail: "FDL Section", Documentation: "Declares non-functional constraints (SLAs, GDPR, HIPAA, OAuth2)."},
	{Label: "feature", Kind: 14, Detail: "FDL Block", Documentation: "Groups related user stories under a product feature."},
	{Label: "story", Kind: 14, Detail: "FDL Block", Documentation: "Declares a user story inside a feature."},
	{Label: "requirement", Kind: 14, Detail: "Story Section", Documentation: "Lists deterministic functional requirements for a story."},
	{Label: "acceptance", Kind: 14, Detail: "Story Section", Documentation: "Given/When/Then acceptance criteria for a story."},
	{Label: "architecture", Kind: 14, Detail: "Story Section", Documentation: "Hierarchical architecture components implementing the story."},
	{Label: "tests", Kind: 14, Detail: "Story Section", Documentation: "Unit, integration, security, or load test definitions."},
	{Label: "implementation", Kind: 14, Detail: "FDL Section", Documentation: "Declares target technology stack (Backend, Frontend, Infrastructure)."},
	{Label: "release", Kind: 14, Detail: "FDL Section", Documentation: "Defines release milestones and version scopes."},
}

var wdlCompletions = []CompletionItem{
	{Label: "workflow", Kind: 14, Detail: "WDL Root", Documentation: "Declares a declarative SDLC workflow (SPEC-104)."},
	{Label: "on", Kind: 14, Detail: "WDL Trigger", Documentation: "Binds a typed domain event to a target pipeline."},
	{Label: "pipeline", Kind: 14, Detail: "WDL DAG", Documentation: "Defines a Directed Acyclic Graph of engineering stages."},
	{Label: "stage", Kind: 14, Detail: "WDL Stage", Documentation: "Defines a concurrency boundary executing processors or fan-out."},
	{Label: "depends", Kind: 14, Detail: "DAG Edge", Documentation: "Declares upstream stage dependencies."},
	{Label: "processor", Kind: 14, Detail: "Stage Processor", Documentation: "Assigns an Engineering Processor to a stage."},
	{Label: "fanout", Kind: 14, Detail: "Concurrency", Documentation: "Runs multiple processors in parallel with wait-all, wait-first, or quorum."},
	{Label: "strategy", Kind: 14, Detail: "Fan-out Strategy", Documentation: "Synchronization strategy: wait-all, wait-first, or quorum."},
	{Label: "minimum", Kind: 14, Detail: "Quorum Threshold", Documentation: "Minimum number of processors that must succeed for quorum."},
	{Label: "processors", Kind: 14, Detail: "Fan-out List", Documentation: "Lists parallel processors inside a fanout block."},
	{Label: "policy", Kind: 14, Detail: "Execution Policy", Documentation: "Declares retry and resource policies for a processor."},
	{Label: "retry", Kind: 14, Detail: "Policy Block", Documentation: "Configures attempts, backoff, and timeout."},
	{Label: "resources", Kind: 14, Detail: "Policy Block", Documentation: "Configures max-workers, memory, and priority."},
	{Label: "gate", Kind: 14, Detail: "Human Gate", Documentation: "Suspends the pipeline until human approval is granted."},
	{Label: "timeout", Kind: 14, Detail: "Gate/Retry Timeout", Documentation: "Duration limit (e.g., 24h, 48h, 15m)."},
	{Label: "approvers", Kind: 14, Detail: "Gate Approvers", Documentation: "Lists roles authorized to approve the gate."},
}

var pmfCompletions = []CompletionItem{
	{Label: "processor", Kind: 14, Detail: "PMF Root", Documentation: "Declares a Processor Manifest (SPEC-105)."},
	{Label: "version", Kind: 14, Detail: "PMF Metadata", Documentation: "Semantic version of the processor."},
	{Label: "api", Kind: 14, Detail: "PMF Metadata", Documentation: "Fénix Runtime ABI version."},
	{Label: "dependencies", Kind: 14, Detail: "PMF Section", Documentation: "Runtime and kernel version constraints."},
	{Label: "capabilities", Kind: 14, Detail: "PMF Section", Documentation: "Declared cognitive capabilities (reasoning, planning, validation)."},
	{Label: "contracts", Kind: 14, Detail: "PMF Contracts", Documentation: "Static consumes/produces/guarantees IR contracts."},
	{Label: "consumes", Kind: 14, Detail: "Contract Input", Documentation: "IR types required from upstream stages."},
	{Label: "produces", Kind: 14, Detail: "Contract Output", Documentation: "IR types emitted by this processor."},
	{Label: "guarantees", Kind: 14, Detail: "Contract Guarantees", Documentation: "Quality invariants guaranteed by the output."},
	{Label: "inference", Kind: 14, Detail: "PMF Inference", Documentation: "Decoupled AI inference profile settings."},
}

var keywordDocs = map[string]string{
	"product":      "**`product <Name>`** (FDL)\n\nDeclares the root product entity compiled into `EngineeringIR` (SPEC-101).",
	"feature":      "**`feature <Name>`** (FDL)\n\nGroups one or more `story` blocks under a cohesive product capability.",
	"story":        "**`story <Name>`** (FDL)\n\nUser story containing `requirement`, `acceptance`, `architecture`, and `tests`.",
	"workflow":     "**`workflow <Name>`** (WDL)\n\nTop-level SDLC orchestration workflow listening to typed events (SPEC-104).",
	"pipeline":     "**`pipeline <Name>`** (WDL)\n\nDirected Acyclic Graph (DAG) of `stage` nodes ordered by `depends`.",
	"fanout":       "**`fanout`** (WDL)\n\nExecutes multiple processors concurrently using `wait-all`, `wait-first`, or `quorum` synchronization (SPEC-103).",
	"gate":         "**`gate <Name>`** (WDL)\n\nSuspends workflow execution until approved via `fenix approve` (SPEC-104).",
	"depends":      "**`depends <Stage>`** (WDL)\n\nDeclares an upstream DAG dependency and chains artifacts via `relations.depends_on`.",
	"contracts":    "**`contracts`** (PMF)\n\nDeclares static `consumes` and `produces` IR types validated across WDL pipelines (SPEC-105).",
}
