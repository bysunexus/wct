package session

import (
	"encoding/json"
	"sync"
)

const busCapacity = 5000

type Event struct {
	Seq  int64
	Type string
	Data []byte
}

// Bus 会话级事件总线：环形缓冲 + 订阅广播。
type Bus struct {
	mu     sync.Mutex
	seq    int64
	buf    []Event
	subs   map[chan Event]struct{}
	closed bool
}

func NewBus() *Bus {
	return &Bus{subs: map[chan Event]struct{}{}}
}

// Publish 写入事件并广播。data 会被序列化为 JSON；序列化失败时使用空对象。
func (b *Bus) Publish(typ string, data any) int64 {
	raw, err := json.Marshal(data)
	if err != nil {
		raw = []byte("{}")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.seq++
	ev := Event{Seq: b.seq, Type: typ, Data: raw}
	b.buf = append(b.buf, ev)
	if len(b.buf) > busCapacity {
		b.buf = b.buf[len(b.buf)-busCapacity:]
	}
	for ch := range b.subs {
		select {
		case ch <- ev:
		default:
			// 慢消费者：丢弃并关闭，由客户端重连后走 resync。
			delete(b.subs, ch)
			close(ch)
		}
	}
	return ev.Seq
}

// LastSeq 返回当前最大序号。
func (b *Bus) LastSeq() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// ErrTooOld 表示 since 之后的事件已被淘汰，需要 resync。
var ErrTooOld = errTooOld{}

type errTooOld struct{}

func (errTooOld) Error() string { return "events too old" }

// Subscribe 订阅事件。since<=0 表示只收新事件；since>0 时补发 Seq>since 的历史事件，
// 若历史已被淘汰返回 ErrTooOld。
func (b *Bus) Subscribe(since int64) (chan Event, []Event, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var replay []Event
	if since > 0 {
		if len(b.buf) > 0 && b.buf[0].Seq > since+1 {
			return nil, nil, ErrTooOld
		}
		if len(b.buf) == 0 && since < b.seq {
			return nil, nil, ErrTooOld
		}
		for _, ev := range b.buf {
			if ev.Seq > since {
				replay = append(replay, ev)
			}
		}
	}
	ch := make(chan Event, 256)
	b.subs[ch] = struct{}{}
	return ch, replay, nil
}

func (b *Bus) Unsubscribe(ch chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(ch)
	}
}
