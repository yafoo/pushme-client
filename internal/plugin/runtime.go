package plugin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	db "PushMe/internal/models"

	"github.com/dop251/goja"
)

// Definition is one enabled plugin, in execution order.
type Definition struct {
	ID      int
	Title   string
	Content string
}

// Pipeline runs the enabled JavaScript plugins for every incoming message.
// The JavaScript runtime is stateful and not safe for concurrent use, so one
// Pipeline serializes calls through its mutex.
type Pipeline struct {
	mu      sync.Mutex
	defs    []Definition
	engine  *engine
	timeout time.Duration
}

type engine struct {
	vm  *goja.Runtime
	run goja.Callable
}

const defaultTimeout = 100 * time.Millisecond

func New(defs []Definition, timeout time.Duration) (*Pipeline, error) {
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	p := &Pipeline{defs: append([]Definition(nil), defs...), timeout: timeout}
	e, err := buildEngine(p.defs)
	if err != nil {
		return nil, err
	}
	p.engine = e
	return p, nil
}

// Reload builds the replacement before swapping it in. If any plugin fails
// to compile, the previously working pipeline remains active.
func (p *Pipeline) Reload(defs []Definition) error {
	e, err := buildEngine(defs)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.defs = append([]Definition(nil), defs...)
	p.engine = e
	p.mu.Unlock()
	return nil
}

func (p *Pipeline) Close() {
	p.mu.Lock()
	p.engine = nil
	p.defs = nil
	p.mu.Unlock()
}

// Process passes a copy of the message through the plugin chain. The caller's
// message is only changed when the entire chain returns successfully. A
// plugin failure must not lose the incoming notification, so callers may keep
// the original message when Process reports an error.
func (p *Pipeline) Process(ctx context.Context, msg *db.Msg) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.engine == nil || p.engine.run == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	obj := p.engine.vm.NewObject()
	for _, field := range []struct {
		name  string
		value string
	}{
		{"title", msg.Title},
		{"content", msg.Content},
		{"date", msg.Date},
		{"type", msg.Type},
		{"theme", msg.Theme},
		{"user", msg.User},
		{"face", msg.Face},
	} {
		_ = obj.Set(field.name, field.value)
	}

	var interrupted atomic.Bool
	timer := time.AfterFunc(p.timeout, func() {
		interrupted.Store(true)
		p.engine.vm.Interrupt(errors.New("插件执行超时"))
	})
	_, err := p.engine.run(goja.Undefined(), obj)
	fired := !timer.Stop()
	p.engine.vm.ClearInterrupt()
	if err != nil {
		// A timed-out runtime may be in an undefined state. Rebuild it before
		// the next message; a syntax error is reported by Reload instead.
		if next, buildErr := buildEngine(p.defs); buildErr == nil {
			p.engine = next
		} else {
			p.engine = nil
		}
		if fired && interrupted.Load() {
			return errors.New("插件执行超时")
		}
		return fmt.Errorf("插件执行失败: %w", err)
	}

	applyString := func(name string, dst *string) {
		v := obj.Get(name)
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			return
		}
		if s, ok := v.Export().(string); ok {
			*dst = s
		}
	}
	applyString("title", &msg.Title)
	applyString("content", &msg.Content)
	applyString("date", &msg.Date)
	applyString("type", &msg.Type)
	applyString("theme", &msg.Theme)
	applyString("user", &msg.User)
	applyString("face", &msg.Face)
	return nil
}

func buildEngine(defs []Definition) (*engine, error) {
	if len(defs) == 0 {
		return &engine{}, nil
	}
	vm := goja.New()
	var b strings.Builder
	b.WriteString("(function () {\nconst plugins = [];\n")
	for i, d := range defs {
		// Keep the historical plugin shape: each entry is a function
		// expression receiving (msg, next). The runtime is the sandbox.
		b.WriteString("plugins.push(\n")
		b.WriteString(d.Content)
		b.WriteString("\n);\n")
		if i < len(defs)-1 {
			b.WriteByte('\n')
		}
	}
	b.WriteString(`
function compose(plugins) {
  return function (msg, next) {
    let index = -1;
    return dispatch(0);
    function dispatch(i) {
      if (i <= index) throw new Error("next() called multiple times");
      index = i;
      let fn = plugins[i];
      if (i === plugins.length) fn = next;
      if (!fn) return true;
      if (typeof fn !== "function") throw new Error("plugin " + (i + 1) + " must be a function");
      return fn(msg, dispatch.bind(null, i + 1));
    }
  };
}
const run = compose(plugins);
return function (msg) { return run(msg, function () {}); };
})()`)
	value, err := vm.RunString(b.String())
	if err != nil {
		return nil, fmt.Errorf("编译插件失败: %w", err)
	}
	run, ok := goja.AssertFunction(value)
	if !ok {
		return nil, errors.New("编译插件失败: 插件集合没有返回可调用函数")
	}
	return &engine{vm: vm, run: run}, nil
}
