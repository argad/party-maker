package semantic

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/siq"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestInferenceLog(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"success", 200, `{"done":true,"message":{"content":"{\"candidate\":\"a\",\"reference\":\"b\",\"relation\":\"same\"}"},"eval_count":42}`},
		{"bad JSON", 200, "invalid\nresponse"},
		{"HTTP error", 503, `{"error":"unavailable"}`},
		{"timeout", 0, ""},
		{"oversized", 500, strings.Repeat("x", 65537)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&buf, nil)).With("room", "ABCD")
			var sent []byte
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				sent, _ = io.ReadAll(req.Body)
				req.Body.Close()
				if tc.status == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			checker, err := New("ollama", "test-model", "", "")
			if err != nil {
				t.Fatal(err)
			}
			checker.client = client
			_, err = checker.Check(context.Background(), log, siq.Question{Answers: []string{"b"}}, "a", false)
			var start, end map[string]any
			dec := json.NewDecoder(&buf)
			if dec.Decode(&start) != nil || dec.Decode(&end) != nil || dec.Decode(new(any)) != io.EOF {
				t.Fatal("expected exactly two records")
			}
			if start["inference_id"] == nil || start["inference_id"] != end["inference_id"] ||
				start["model"] != "test-model" || end["room"] != "ABCD" || end["duration_ms"] == nil ||
				start["input"] != string(sent) || end["output"] != tc.body[:min(len(tc.body), 65536)] {
				t.Fatal("missing metadata or mismatched request/response")
			}
			if tc.status != 0 && end["http_status"] != float64(tc.status) {
				t.Fatal("missing HTTP status")
			}
			if len(tc.body) > 65536 && end["output_truncated"] != true {
				t.Fatal("missing truncation flag")
			}
			if tc.name == "success" {
				if err != nil || end["verdict"] != "same" || end["credit"] != "full" {
					t.Fatalf("unexpected result: %v, %v", end, err)
				}
			} else if err == nil || end["level"] != "WARN" || end["err"] != err.Error() {
				t.Fatal("expected logged error")
			}
		})
	}
}

// Integration check against an installed model. Normal CI needs no Ollama.
func TestLocalModel(t *testing.T) {
	model := os.Getenv("PM_TEST_AI_MODEL")
	if model == "" {
		t.Skip("set PM_TEST_AI_MODEL to run local inference")
	}
	checker, err := New("ollama", model, "", "")
	if err != nil {
		t.Fatal(err)
	}
	const track = "Pharaoh, Boulevard Depo- 5 минут назад"
	for _, tc := range []struct {
		question, reference, answer string
		want                        siq.Credit
	}{
		{"Как называется врач, который лечит глаза?", "офтальмолог", "окулист", siq.FullCredit},
		{"", "уоллес и громит: проклятие кролика-оборотня", "Побег из курятника", siq.NoCredit},
		{"", "уоллес и громит: проклятие кролика-оборотня", "Wallace & Gromit: The Curse of the Were-Rabbit", siq.FullCredit},
		{"", "Rag'n'Bone Man - Human", "I am only human", siq.HalfCredit},
		{"", "Rag'n'Bone Man - Human", "The Killers — Human", siq.NoCredit},
		{"", track, "5 минту назад", siq.HalfCredit},
		{"", track, "Boulevard Depo", siq.HalfCredit},
		{"", track, "Pharaoh и Boulevard Depo — 5 минут назад", siq.FullCredit},
		{"", track, "Pharaoh — 10 минут назад", siq.NoCredit},
		{"Какой царь основал Санкт-Петербург?", "Пётр I", "Пётр II", siq.NoCredit},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			q := siq.Question{Answers: []string{tc.reference}, Scenario: []siq.Atom{{Kind: siq.AtomText, Text: tc.question}}}
			if tc.reference == track || tc.reference == "Rag'n'Bone Man - Human" {
				q.Scenario = []siq.Atom{{Kind: siq.AtomAudio}}
			}
			got, err := checker.Check(ctx, slog.Default(), q, tc.answer, true)
			if err != nil || got != tc.want {
				t.Fatalf("accepted=%v, err=%v", got, err)
			}
		})
	}
}

func TestProviderConfig(t *testing.T) {
	if c, err := New("ollama", "", "", ""); err != nil || c != nil {
		t.Fatal("expected disabled checker")
	}
	for _, tc := range [][3]string{{"invalid", "model", "key"}, {"openrouter", "", "key"}, {"openrouter", "model", " "}} {
		if _, err := New(tc[0], tc[1], tc[2], ""); err == nil {
			t.Errorf("accepted invalid config %v", tc)
		}
	}
}

func TestOpenRouterProxy(t *testing.T) {
	for _, proxy := range []string{"http://127.0.0.1:10809", "socks5h://127.0.0.1:10808"} {
		c, err := New("openrouter", "test", "dummy", proxy)
		if err != nil {
			t.Fatal(err)
		}
		tr := c.client.Transport.(*http.Transport)
		if tr == http.DefaultTransport {
			t.Fatal("proxy must not modify the global transport")
		}
		for target, want := range map[string]bool{
			"https://openrouter.ai/api/v1/chat/completions": true,
			"http://openrouter.ai":                          false,
			"https://openrouter.ai.example.com":             false,
			"https://party.argad.xyz/media/test":            false,
			"http://127.0.0.1:11434/api/chat":               false,
		} {
			req, err := http.NewRequest(http.MethodPost, target, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tr.Proxy(req)
			if err != nil || (got != nil) != want || (want && got.String() != proxy) {
				t.Fatalf("unexpected proxy for %s: %v, %v", target, got, err)
			}
		}
	}
	if _, err := New("openrouter", "test", "dummy", "invalid"); err == nil {
		t.Fatal("invalid proxy must fail at startup")
	}
	if c, err := New("ollama", "test", "", "invalid"); err != nil || c.client.Transport != nil {
		t.Fatal("Ollama should ignore PM_OPENROUTER_PROXY")
	}
}

func TestOpenRouter(t *testing.T) {
	for _, tc := range []struct {
		name, content, finish string
		music, half           bool
		want                  siq.Credit
		wantErr               bool
	}{
		{"match", `{"candidate":"a","reference":"b","relation":"same"}`, "stop", false, false, siq.FullCredit, false},
		{"artist", `{"comparison":"artist only","result":"artist"}`, "stop", true, true, siq.HalfCredit, false},
		{"half disabled", `{"comparison":"artist only","result":"artist"}`, "stop", true, false, siq.NoCredit, false},
		{"truncated", `{"candidate":"a","reference":"b","relation":"same"}`, "length", false, false, siq.NoCredit, true},
		{"invalid verdict", "bad", "stop", false, false, siq.NoCredit, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checker, err := New("openrouter", "vendor/model", "secret-key", "")
			if err != nil {
				t.Fatal(err)
			}
			q := siq.Question{Answers: []string{"b"}}
			field := "relation"
			if tc.music {
				field = "result"
				q.Answers = []string{"Queen - We Will Rock You"}
				q.Scenario = []siq.Atom{{Kind: siq.AtomAudio}}
			}
			checker.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				defer req.Body.Close()
				if req.URL.String() != "https://openrouter.ai/api/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer secret-key" {
					t.Fatal("bad OpenRouter endpoint or auth")
				}
				var payload struct {
					Model  string
					Format struct {
						Type       string
						JSONSchema struct {
							Strict bool
							Schema struct{ Properties map[string]json.RawMessage }
						} `json:"json_schema"`
					} `json:"response_format"`
				}
				if json.NewDecoder(req.Body).Decode(&payload) != nil || payload.Model != "vendor/model" || payload.Format.Type != "json_schema" || !payload.Format.JSONSchema.Strict || payload.Format.JSONSchema.Schema.Properties[field] == nil {
					t.Fatal("bad structured output request")
				}
				body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": tc.finish, "message": map[string]string{"content": tc.content}}}})
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
			})
			var logs bytes.Buffer
			got, err := checker.Check(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), q, "a", tc.half)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("got %v, %v", got, err)
			}
			if strings.Contains(logs.String(), "secret-key") {
				t.Fatal("logged key")
			}
		})
	}
}
