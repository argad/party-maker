// Package tts готовит озвучку вопросов локально, одним процессом на GPU.
package tts

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// В ключ входят ревизия модели и версия настроек синтеза. Скорость
// меняет браузер при проигрывании, WAV для всех скоростей один.
const version = "qwen3-1.7b-custom-0c0e3051-v1"

type Engine struct {
	dir    string
	log    *slog.Logger
	mu     sync.Mutex
	cmd    *exec.Cmd
	input  *json.Encoder
	output *json.Decoder
	idle   *time.Timer
	closed bool
}

func New(dir string, log *slog.Logger) (*Engine, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Join(dir, ".tts", "cache"), 0700); err != nil {
		return nil, err
	}
	return &Engine{dir: dir, log: log}, nil
}

func (e *Engine) start() error {
	python := filepath.Join(e.dir, ".tts", "venv", "Scripts", "python.exe")
	if _, err := os.Stat(python); os.IsNotExist(err) {
		python = filepath.Join(e.dir, ".tts", "venv", "bin", "python")
	}
	cmd := exec.Command(python, "-X", "utf8", filepath.Join(e.dir, "tts", "worker.py"))
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	e.cmd = cmd
	e.input = json.NewEncoder(stdin)
	e.output = json.NewDecoder(stdout)
	return nil
}

func (e *Engine) stop() {
	if e.idle != nil {
		e.idle.Stop()
		e.idle = nil
	}
	if e.cmd != nil {
		_ = e.cmd.Process.Kill()
		_ = e.cmd.Wait()
		e.cmd = nil
	}
}

func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	e.stop()
}

func (e *Engine) clip(voice, text string) Clip {
	id := fmt.Sprintf("%x.wav", sha256.Sum256([]byte(version+"\x00"+voice+"\x00"+text)))
	return Clip{ID: id, Path: filepath.Join(e.dir, ".tts", "cache", id)}
}

func (e *Engine) synthesize(ctx context.Context, voice, text string, c Clip) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.closed {
		return errors.New("озвучка отключена")
	}
	if c.measure() {
		return nil
	}
	if e.cmd == nil {
		if err := e.start(); err != nil {
			return err
		}
	}
	if e.idle != nil {
		e.idle.Stop()
	}
	defer func() {
		// Между партиями возвращаем память видеокарты Ollama.
		var timer *time.Timer
		timer = time.AfterFunc(30*time.Second, func() {
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.idle == timer {
				e.stop()
			}
		})
		e.idle = timer
	}()
	f, err := os.CreateTemp(filepath.Dir(c.Path), "*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Close(); err != nil {
		return err
	}

	timeout, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	proc := e.cmd.Process
	stop := context.AfterFunc(timeout, func() { _ = proc.Kill() })
	var reply struct{ OK bool }
	err = e.input.Encode(map[string]string{"text": text, "voice": voice, "path": tmp})
	if err == nil {
		err = e.output.Decode(&reply)
	}
	if !stop() || err != nil {
		e.stop()
		if timeout.Err() != nil {
			return timeout.Err()
		}
		return fmt.Errorf("процесс Qwen3-TTS: %w", err)
	}
	if !reply.OK {
		return errors.New("ошибка синтеза Qwen3-TTS")
	}
	if !(&Clip{Path: tmp}).measure() {
		return io.ErrUnexpectedEOF
	}
	return os.Rename(tmp, c.Path)
}
