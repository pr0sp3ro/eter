// Package mpv talks to a long-running mpv process over its JSON IPC socket.
package mpv

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

const commandTimeout = 5 * time.Second

var ErrClosed = errors.New("mpv connection closed")

// Event is an mpv event. For property-change events Name and Data hold the
// property and its new value, Data is empty when the property is unavailable.
type Event struct {
	Event     string          `json:"event"`
	Name      string          `json:"name"`
	Data      json.RawMessage `json:"data"`
	Reason    string          `json:"reason"`
	FileError string          `json:"file_error"`
}

type message struct {
	Event
	RequestID int64  `json:"request_id"`
	Error     string `json:"error"`
}

type reply struct {
	data json.RawMessage
	err  error
}

type Client struct {
	conn    net.Conn
	writeMu sync.Mutex

	mu        sync.Mutex
	nextID    int64
	observeID int64
	pending   map[int64]chan reply
	// The event queue is unbounded so that the reader never blocks on a slow
	// consumer, which would also block replies to commands.
	queue  []Event
	notify chan struct{}
	closed bool
	done   chan struct{}
}

func Dial(socket string) (*Client, error) {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return nil, err
	}

	client := &Client{
		conn:    conn,
		pending: map[int64]chan reply{},
		notify:  make(chan struct{}, 1),
		done:    make(chan struct{}),
	}

	go client.read()

	return client, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

// Command sends a command and waits for its reply.
func (c *Client) Command(args ...any) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrClosed
	}

	c.nextID++
	id := c.nextID
	replies := make(chan reply, 1)
	c.pending[id] = replies
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	line, err := json.Marshal(map[string]any{"command": args, "request_id": id})
	if err != nil {
		return nil, err
	}

	c.writeMu.Lock()
	c.conn.SetWriteDeadline(time.Now().Add(commandTimeout))
	_, err = c.conn.Write(append(line, '\n'))
	c.writeMu.Unlock()

	if err != nil {
		return nil, err
	}

	select {
	case result := <-replies:
		return result.data, result.err
	case <-c.done:
		return nil, ErrClosed
	case <-time.After(commandTimeout):
		return nil, fmt.Errorf("mpv did not answer %v", args[0])
	}
}

func (c *Client) Get(property string, target any) error {
	data, err := c.Command("get_property", property)
	if err != nil {
		return err
	}

	return json.Unmarshal(data, target)
}

func (c *Client) Set(property string, value any) error {
	_, err := c.Command("set_property", property, value)

	return err
}

func (c *Client) Observe(property string) error {
	c.mu.Lock()
	c.observeID++
	id := c.observeID
	c.mu.Unlock()

	_, err := c.Command("observe_property", id, property)

	return err
}

// NextEvent blocks until an event arrives. It returns false once the
// connection is closed and all queued events were delivered.
func (c *Client) NextEvent() (Event, bool) {
	for {
		c.mu.Lock()
		if len(c.queue) > 0 {
			event := c.queue[0]
			c.queue = c.queue[1:]
			c.mu.Unlock()

			return event, true
		}

		closed := c.closed
		c.mu.Unlock()

		if closed {
			return Event{}, false
		}

		select {
		case <-c.notify:
		case <-c.done:
		}
	}
}

func (c *Client) read() {
	scanner := bufio.NewScanner(c.conn)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		var msg message

		err := json.Unmarshal(scanner.Bytes(), &msg)
		if err != nil {
			continue
		}

		if msg.Event.Event != "" {
			c.pushEvent(msg.Event)
			continue
		}

		c.mu.Lock()
		replies := c.pending[msg.RequestID]
		c.mu.Unlock()

		if replies == nil {
			continue
		}

		result := reply{data: msg.Data}
		if msg.Error != "success" {
			result.err = fmt.Errorf("mpv: %s", msg.Error)
		}

		replies <- result
	}

	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	close(c.done)
}

func (c *Client) pushEvent(event Event) {
	c.mu.Lock()
	c.queue = append(c.queue, event)
	c.mu.Unlock()

	select {
	case c.notify <- struct{}{}:
	default:
	}
}
